package exports

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/template"
	"time"

	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	_ "github.com/duckdb/duckdb-go/v2"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/opt-nc/geol/v2/cmd/product"
	"github.com/opt-nc/geol/v2/utilities"
)

const (
	padding  = 2
	maxWidth = 60
)

var (
	helpStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("#626262")).Render
	currentDBPath string
)

// cleanupDuckDBFiles removes the DuckDB database and WAL files
func cleanupDuckDBFiles() {
	if currentDBPath != "" {
		// Remove WAL file
		walPath := currentDBPath + ".wal"
		if err := os.Remove(walPath); err == nil {
			log.Info().Msgf("Removed WAL file: %s", walPath)
		}
		// Remove main database file
		if err := os.Remove(currentDBPath); err == nil {
			log.Info().Msgf("Removed database file: %s", currentDBPath)
		}
	}
}

type productProcessedMsg string

type model struct {
	progress          progress.Model
	totalProducts     int
	processed         int
	done              bool
	progressMessage   string
	completionMessage string
}

type identifiers struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type productData struct {
	Name          string                `json:"name"`
	Aliases       []string              `json:"aliases"`
	Label         string                `json:"label"`
	Category      string                `json:"category"`
	Tags          []utilities.Tag       `json:"tags"`
	Identifiers   []identifiers         `json:"identifiers"`
	URI           string                `json:"links.html"`
	DescriptionMD string                `json:"-"`
	Releases      []product.ReleaseInfo `json:"releases"`
}

type productDataMap struct {
	Products map[string]*productData
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m, tea.Quit

	case tea.WindowSizeMsg:
		width := msg.Width - padding*2 - 4
		if width > maxWidth {
			width = maxWidth
		}
		m.progress = progress.New(progress.WithWidth(width))
		return m, nil

	case productProcessedMsg:
		m.processed++
		percent := float64(m.processed) / float64(m.totalProducts)
		if m.processed >= m.totalProducts {
			m.done = true
			return m, tea.Sequence(
				m.progress.SetPercent(1.0),
				tea.Quit,
			)
		}
		return m, m.progress.SetPercent(percent)

	case progress.FrameMsg:
		var cmd tea.Cmd
		m.progress, cmd = m.progress.Update(msg)
		return m, cmd

	default:
		return m, nil
	}
}

func (m model) View() tea.View {
	pad := strings.Repeat(" ", padding)
	count := fmt.Sprintf(" %d/%d", m.processed, m.totalProducts)
	content := "\n" +
		pad + m.progress.View() + count + "\n\n"
	if m.done {
		content += pad + lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Render("✓") + " " + m.completionMessage + "\n"
	} else {
		content += pad + helpStyle(m.progressMessage)
	}

	return tea.NewView(content)
}

// fetchAllProductData retrieves all product information and details from the API in a single pass
func fetchAllProductData(cmd *cobra.Command) (*productDataMap, error) {
	// Get products from cache
	productsPath, err := utilities.GetProductsPath()
	if err != nil {
		log.Error().Err(err).Msg("Error retrieving products path")
		return nil, err
	}

	products, err := utilities.GetProductsWithCacheRefresh(cmd, productsPath)
	if err != nil {
		log.Error().Err(err).Msg("Error retrieving products from cache")
		return nil, err
	}

	allData := &productDataMap{
		Products: make(map[string]*productData),
	}

	// Read API delay from environment variable
	var apiDelay time.Duration
	if delayStr := os.Getenv("GEOL_API_DELAY_MS"); delayStr != "" {
		if delayMs, err := strconv.Atoi(delayStr); err == nil && delayMs > 0 {
			apiDelay = time.Duration(delayMs) * time.Millisecond
			log.Info().Msgf("GEOL_API_DELAY_MS: API delay set to %v ms between requests (export GEOL_API_DELAY_MS=50 to change, or 0 to disable)", apiDelay)
		}
	}

	var missingDescriptions []string

	isTTY := term.IsTerminal(int(os.Stdout.Fd()))

	// processProduct fetches and stores all data for a single product, returning false on fatal error.
	processProduct := func(productName string) bool {
		url := utilities.APIUrl + "products/" + productName
		resp, err := http.Get(url)
		if err != nil {
			log.Warn().Err(err).Msgf("Error requesting %s, skipping", productName)
			return true
		}

		body, err := io.ReadAll(resp.Body)
		if cerr := resp.Body.Close(); cerr != nil {
			log.Warn().Err(cerr).Msgf("Error closing HTTP body for %s", productName)
		}
		if err != nil {
			log.Warn().Err(err).Msgf("Error reading response for %s, skipping", productName)
			return true
		}

		if resp.StatusCode != 200 {
			log.Error().Msgf("Client error for product %s: API returned status %d", productName, resp.StatusCode)
			cleanupDuckDBFiles()
			log.Fatal().Msg("Try to export GEOL_API_DELAY_MS=200 to add a delay between API requests and avoid overloading the API then retry")
			return false
		}

		var apiResp struct {
			Result struct {
				Name           string        `json:"name"`
				Aliases        []string      `json:"aliases"`
				Label          string        `json:"label"`
				Category       string        `json:"category"`
				Tags           []string      `json:"tags"`
				Identifiers    []identifiers `json:"identifiers"`
				VersionCommand string        `json:"versionCommand"`
				Links          struct {
					Html string `json:"html"`
				} `json:"links"`
			} `json:"result"`
		}

		if err := json.Unmarshal(body, &apiResp); err != nil {
			log.Warn().Err(err).Msgf("Error decoding JSON for %s, skipping", productName)
			return true
		}

		prodData, err := product.FetchProductData(productName)
		if err != nil {
			log.Warn().Err(err).Msgf("Error fetching product data for %s, skipping", productName)
			return true
		}

		describeIDs := make([]product.DescribeIdentifier, 0, len(apiResp.Result.Identifiers))
		for _, id := range apiResp.Result.Identifiers {
			describeIDs = append(describeIDs, product.DescribeIdentifier{Type: id.Type, Id: id.ID})
		}
		descriptionMD, err := product.BuildDescriptionMarkdown(productName, apiResp.Result.Aliases, apiResp.Result.VersionCommand, describeIDs)
		if err != nil {
			missingDescriptions = append(missingDescriptions, productName)
		}

		allData.Products[productName] = &productData{
			DescriptionMD: descriptionMD,
			Name:          apiResp.Result.Name,
			Aliases:       apiResp.Result.Aliases,
			Label:         apiResp.Result.Label,
			Category:      apiResp.Result.Category,
			Tags:          utilities.ConvertTagStringsToTags(apiResp.Result.Tags),
			Identifiers:   apiResp.Result.Identifiers,
			URI:           apiResp.Result.Links.Html,
			Releases:      prodData.Releases,
		}
		return true
	}

	if isTTY {
		// Interactive mode: show bubbletea progress bar
		m := model{
			progress:          progress.New(progress.WithWidth(maxWidth)),
			totalProducts:     len(products.Products),
			processed:         0,
			done:              false,
			progressMessage:   "Fetching all product data from API...",
			completionMessage: "All product data fetched!",
		}

		p := tea.NewProgram(m)

		go func() {
			for productName := range products.Products {
				processProduct(productName)
				p.Send(productProcessedMsg(productName))
				if apiDelay > 0 {
					time.Sleep(apiDelay)
				}
			}
		}()

		if _, err := p.Run(); err != nil {
			log.Error().Err(err).Msg("Error running progress display")
			return nil, err
		}
	} else {
		// Non-interactive mode (no TTY): process sequentially with log output
		total := len(products.Products)
		i := 0
		for productName := range products.Products {
			i++
			log.Info().Msgf("Fetching product data [%d/%d]: %s", i, total, productName)
			processProduct(productName)
			if apiDelay > 0 {
				time.Sleep(apiDelay)
			}
		}
	}

	log.Info().Msgf("Fetched data for %d products", len(allData.Products))
	if len(missingDescriptions) > 0 {
		sort.Strings(missingDescriptions)
		log.Warn().Msgf("%d products without description (missing from products_descriptions): %s", len(missingDescriptions), strings.Join(missingDescriptions, ", "))
	}
	return allData, nil
}

// fetchAllCategories retrieves all categories from the API
func fetchAllCategories() (map[string]utilities.Category, error) {
	// Fetch categories from API
	resp, err := http.Get(utilities.APIUrl + "categories")
	if err != nil {
		log.Error().Err(err).Msg("Error fetching categories")
		return nil, err
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			log.Error().Err(err).Msg("Error closing response body")
		}
	}()

	if resp.StatusCode != 200 {
		log.Error().Msgf("Client error fetching categories: API returned status %d", resp.StatusCode)
		cleanupDuckDBFiles()
		log.Fatal().Msg("Try to export GEOL_API_DELAY_MS=200 to add a delay between API requests and avoid overloading the API then retry")
	}

	var apiResp struct {
		Result []utilities.Category `json:"result"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		log.Error().Err(err).Msg("Error decoding categories JSON")
		return nil, err
	}

	categories := make(map[string]utilities.Category)
	for _, category := range apiResp.Result {
		categories[category.Name] = category
	}

	log.Info().Msgf("Fetched %d categories", len(categories))
	return categories, nil
}

// fetchAllTags retrieves all tags from the API
func fetchAllTags() (map[string]utilities.Tag, error) {
	// Fetch tags from API
	resp, err := http.Get(utilities.APIUrl + "tags")
	if err != nil {
		log.Error().Err(err).Msg("Error fetching tags")
		return nil, err
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			log.Error().Err(err).Msg("Error closing response body")
		}
	}()

	if resp.StatusCode != 200 {
		log.Error().Msgf("Client error fetching tags: API returned status %d", resp.StatusCode)
		cleanupDuckDBFiles()
		log.Fatal().Msg("Try to export GEOL_API_DELAY_MS=200 to add a delay between API requests and avoid overloading the API then retry")
	}

	var apiResp struct {
		Result []utilities.Tag `json:"result"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		log.Error().Err(err).Msg("Error decoding tags JSON")
		return nil, err
	}

	tags := make(map[string]utilities.Tag)
	for _, tag := range apiResp.Result {
		tags[tag.Name] = tag
	}

	log.Info().Msgf("Fetched %d tags", len(tags))
	return tags, nil
}

// createAboutTable creates the 'about' table and inserts metadata
func createAboutTable(db *sql.DB) error {

	// Create 'about' table if not exists
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS about (
			git_version TEXT NOT NULL,
			git_commit TEXT NOT NULL,
			go_version TEXT NOT NULL,
			platform TEXT NOT NULL,
			github_url TEXT NOT NULL,
			generated_at TIMESTAMP DEFAULT date_trunc('second', CURRENT_TIMESTAMP AT TIME ZONE 'UTC') NOT NULL,
			generated_at_tz TIMESTAMPTZ DEFAULT date_trunc('second', CURRENT_TIMESTAMP) NOT NULL
		)`)
	if err != nil {
		return fmt.Errorf("error creating 'about' table: %w", err)
	}

	// Add comment to 'about' table
	_, err = db.Exec(`COMMENT ON TABLE about IS '` + CommentTableAbout + `'`)
	if err != nil {
		return fmt.Errorf("error adding comment to 'about' table: %w", err)
	}

	// Add comments to 'about' table columns
	_, err = db.Exec(`
		COMMENT ON COLUMN about.git_version IS '` + CommentColAboutGitVersion + `';
		COMMENT ON COLUMN about.git_commit IS '` + CommentColAboutGitCommit + `';
		COMMENT ON COLUMN about.go_version IS '` + CommentColAboutGoVersion + `';
		COMMENT ON COLUMN about.platform IS '` + CommentColAboutPlatform + `';
		COMMENT ON COLUMN about.github_url IS '` + CommentColAboutGithubURL + `';
		COMMENT ON COLUMN about.generated_at IS '` + CommentColAboutGeneratedAt + `';
		COMMENT ON COLUMN about.generated_at_tz IS '` + CommentColAboutGeneratedTz + `';
	`)
	if err != nil {
		return fmt.Errorf("error adding comments to 'about' columns: %w", err)
	}

	// Insert values into 'about' table
	_, err = db.Exec(`INSERT INTO about (git_version, git_commit, go_version, platform, github_url) 
		VALUES (?, ?, ?, ?, ?)`,
		utilities.Version, utilities.Commit, utilities.GoVersion,
		fmt.Sprintf("%s/%s", utilities.PlatformOs, utilities.PlatformArch),
		"https://github.com/opt-nc/geol/v2")
	log.Info().Msg("Inserted metadata into \"about\" table")
	if err != nil {
		return fmt.Errorf("error inserting into 'about' table: %w", err)
	}

	return nil
}

// createTempDetailsTable creates the 'details_temp' table and inserts product details
func createTempDetailsTable(db *sql.DB, allData *productDataMap) error {
	// Create 'details_temp' table if not exists
	_, err := db.Exec(`CREATE TEMP TABLE IF NOT EXISTS details_temp (
			product_id TEXT,
			release_cycle TEXT,
			is_lts BOOLEAN,
			release TEXT,
			latest TEXT,
			latest_release TEXT,
			eol TEXT
		)`)
	if err != nil {
		log.Error().Err(err).Msg("Error creating 'details_temp' table")
		return err
	}

	// Add comment to 'details_temp' table
	_, err = db.Exec(`COMMENT ON TABLE details_temp IS '` + CommentTableDetailsTemp + `'`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comment to 'details_temp' table")
		return err
	}

	// Get product IDs from the products table
	rows, err := db.Query(`SELECT id FROM products`)
	if err != nil {
		log.Error().Err(err).Msg("Error querying products from database")
		return err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			log.Error().Err(err).Msg("Error closing rows")
		}
	}()

	var productIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			log.Error().Err(err).Msg("Error scanning product ID")
			return err
		}
		productIDs = append(productIDs, id)
	}

	if err := rows.Err(); err != nil {
		log.Error().Err(err).Msg("Error iterating over product rows")
		return err
	}

	// Insert product details for each product in the database
	for _, productID := range productIDs {
		if prodData, exists := allData.Products[productID]; exists {
			// Insert each release into the details_temp table
			for _, release := range prodData.Releases {
				_, err = db.Exec(`INSERT INTO details_temp (product_id, release_cycle, is_lts, release, latest, latest_release, eol) 
						VALUES (?, ?, ?, ?, ?, ?, ?)`,
					productID,
					release.Name,
					release.LTS,
					release.ReleaseDate,
					release.LatestName,
					release.LatestDate,
					release.EolFrom,
				)
				if err != nil {
					log.Error().Err(err).Msgf("Error inserting release data for %s", productID)
				}
			}
		}
	}

	//log.Info().Msg("Populated \"details_temp\" table")
	return nil
}

// createDetailsTable creates the final 'details' table from 'details_temp' with proper date types
func createDetailsTable(db *sql.DB, skipIntegrity bool) error {
	tmpl := template.Must(template.New("details").Parse(`CREATE TABLE IF NOT EXISTS details (
		product_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		release_cycle TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		is_lts BOOLEAN{{if not .SkipIntegrity}} NOT NULL{{end}},
		release_date DATE{{if not .SkipIntegrity}} NOT NULL{{end}},
		latest TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		latest_release_date DATE,
		eol_date DATE{{if not .SkipIntegrity}},
		PRIMARY KEY (product_id, release_cycle),
		FOREIGN KEY (product_id) REFERENCES products(id){{end}}
	)`))

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
		log.Error().Err(err).Msg("Error executing template for 'details' table")
		return err
	}

	// Create 'details' table with DATE columns for release_date, latest_release_date, and eol
	_, err := db.Exec(buf.String())
	if err != nil {
		log.Error().Err(err).Msg("Error creating 'details' table")
		return err
	}

	// Insert data from details_temp, converting empty strings to NULL and casting to DATE
	_, err = db.Exec(`INSERT INTO details (product_id, release_cycle, is_lts, release_date, latest, latest_release_date, eol_date)
		SELECT 
			product_id,
			release_cycle,
			is_lts,
			CASE WHEN release = '' THEN NULL ELSE TRY_CAST(release AS DATE) END,
			latest,
			CASE WHEN latest_release = '' THEN NULL ELSE TRY_CAST(latest_release AS DATE) END,
			CASE WHEN eol = '' THEN NULL ELSE TRY_CAST(eol AS DATE) END
		FROM details_temp
		ORDER BY product_id`)
	if err != nil {
		log.Error().Err(err).Msg("Error inserting data into 'details' table")
		return err
	}

	// Add comment to 'details' table
	_, err = db.Exec(`COMMENT ON TABLE details IS '` + CommentTableDetails + `'`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comment to 'details' table")
		return err
	}

	// Add comments to 'details' table columns
	_, err = db.Exec(`
		COMMENT ON COLUMN details.product_id IS '` + CommentColDetailsProductID + `';
		COMMENT ON COLUMN details.release_cycle IS '` + CommentColDetailsCycle + `';
		COMMENT ON COLUMN details.is_lts IS '` + CommentColDetailsIsLTS + `';
		COMMENT ON COLUMN details.release_date IS '` + CommentColDetailsReleaseDate + `';
		COMMENT ON COLUMN details.latest IS '` + CommentColDetailsLatest + `';
		COMMENT ON COLUMN details.latest_release_date IS '` + CommentColDetailsLatestReleaseDate + `';
		COMMENT ON COLUMN details.eol_date IS '` + CommentColDetailsEOLDate + `';
	`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comments to 'details' columns")
		return err
	}

	log.Info().Msg("Created and populated \"details\" table")

	return nil
}

// createProductsTable creates the 'products' table and inserts product information
func createProductsTable(db *sql.DB, allData *productDataMap, skipIntegrity bool) error {
	tmpl := template.Must(template.New("products").Parse(`CREATE TABLE IF NOT EXISTS products (
		id TEXT{{if not .SkipIntegrity}} PRIMARY KEY NOT NULL{{end}},
		label TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		category_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		uri TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}{{if not .SkipIntegrity}},
		FOREIGN KEY (category_id) REFERENCES categories(id){{end}}
	)`))

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
		log.Error().Err(err).Msg("Error executing template for 'products' table")
		return err
	}

	// Create 'products' table if not exists
	_, err := db.Exec(buf.String())
	if err != nil {
		log.Error().Err(err).Msg("Error creating 'products' table")
		return err
	}

	// Add comment to 'products' table
	_, err = db.Exec(`COMMENT ON TABLE products IS '` + CommentTableProducts + `'`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comment to 'products' table")
		return err
	}

	// Add comments to 'products' table columns
	_, err = db.Exec(`
		COMMENT ON COLUMN products.id IS '` + CommentColProductsID + `';
		COMMENT ON COLUMN products.label IS '` + CommentColProductsLabel + `';
		COMMENT ON COLUMN products.category_id IS '` + CommentColProductsCategoryID + `';
		COMMENT ON COLUMN products.uri IS '` + CommentColProductsURI + `';
	`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comments to 'products' columns")
		return err
	}

	// Collect all products
	type productEntry struct {
		id         string
		label      string
		categoryID string
		uri        string
	}
	var allProductsSlice []productEntry

	for _, prodData := range allData.Products {
		allProductsSlice = append(allProductsSlice, productEntry{
			id:         prodData.Name,
			label:      prodData.Label,
			categoryID: prodData.Category,
			uri:        prodData.URI,
		})
	}

	// Sort products by id using DuckDB
	// First insert all data into a temporary table, then insert sorted
	_, err = db.Exec(`CREATE TEMP TABLE IF NOT EXISTS products_temp (
			id TEXT,
			label TEXT,
			category_id TEXT,
			uri TEXT
		)`)
	if err != nil {
		log.Error().Err(err).Msg("Error creating products_temp table")
		return err
	}

	for _, entry := range allProductsSlice {
		_, err = db.Exec(`INSERT INTO products_temp (id, label, category_id, uri) VALUES (?, ?, ?, ?)`,
			entry.id,
			entry.label,
			entry.categoryID,
			entry.uri,
		)
		if err != nil {
			log.Error().Err(err).Msgf("Error inserting product %s into temp table", entry.id)
		}
	}

	// Insert from temp table sorted by id
	_, err = db.Exec(`INSERT INTO products (id, label, category_id, uri) 
		SELECT id, label, category_id, uri FROM products_temp ORDER BY id`)
	if err != nil {
		log.Error().Err(err).Msg("Error inserting sorted products")
		return err
	}

	log.Info().Msg("Created and populated \"products\" table")

	return nil
}

// createProductsDescriptionsTable creates the 'products_descriptions' table holding the markdown description of each product
func createProductsDescriptionsTable(db *sql.DB, allData *productDataMap, skipIntegrity bool) error {
	tmpl := template.Must(template.New("products_descriptions").Parse(`CREATE TABLE IF NOT EXISTS products_descriptions (
		product_id TEXT{{if not .SkipIntegrity}} NOT NULL UNIQUE REFERENCES products(id){{end}},
		description_md TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}
	)`))

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
		return fmt.Errorf("error executing template for 'products_descriptions' table: %w", err)
	}
	if _, err := db.Exec(buf.String()); err != nil {
		return fmt.Errorf("error creating 'products_descriptions' table: %w", err)
	}

	_, err := db.Exec(`
		COMMENT ON TABLE products_descriptions IS '` + CommentTableProductsDescriptions + `';
		COMMENT ON COLUMN products_descriptions.product_id IS '` + CommentColProductsDescriptionsProductID + `';
		COMMENT ON COLUMN products_descriptions.description_md IS '` + CommentColProductsDescriptionsMD + `';
	`)
	if err != nil {
		return fmt.Errorf("error adding comments to 'products_descriptions': %w", err)
	}

	ids := make([]string, 0, len(allData.Products))
	for id, prodData := range allData.Products {
		if prodData.DescriptionMD != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)

	for _, id := range ids {
		if _, err := db.Exec(`INSERT INTO products_descriptions (product_id, description_md) VALUES (?, ?)`,
			id, allData.Products[id].DescriptionMD); err != nil {
			log.Error().Err(err).Msgf("Error inserting description of product %s", id)
		}
	}

	log.Info().Msg("Created and populated \"products_descriptions\" table")
	return nil
}

func createAliasesTable(db *sql.DB, allData *productDataMap, skipIntegrity bool) error {
	tmpl := template.Must(template.New("aliases").Parse(`CREATE TABLE IF NOT EXISTS aliases (
		id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		product_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}{{if not .SkipIntegrity}},
		PRIMARY KEY (id, product_id),
		FOREIGN KEY (product_id) REFERENCES products(id){{end}}
	)`))

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
		log.Error().Err(err).Msg("Error executing template for 'aliases' table")
		return err
	}

	// Create 'aliases' table if not exists
	_, err := db.Exec(buf.String())
	if err != nil {
		log.Error().Err(err).Msg("Error creating 'aliases' table")
		return err
	}

	// Add comment to 'aliases' table
	_, err = db.Exec(`COMMENT ON TABLE aliases IS '` + CommentTableAliases + `'`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comment to 'aliases' table")
		return err
	}
	// Add comments to 'aliases' table columns
	_, err = db.Exec(`
		COMMENT ON COLUMN aliases.id IS '` + CommentColAliasesID + `';
		COMMENT ON COLUMN aliases.product_id IS '` + CommentColAliasesProductID + `';
	`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comments to 'aliases' columns")
		return err
	}

	// Get product IDs from the products table
	rows, err := db.Query(`SELECT id FROM products`)
	if err != nil {
		log.Error().Err(err).Msg("Error querying products from database")
		return err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			log.Error().Err(err).Msg("Error closing rows")
		}
	}()

	var productIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			log.Error().Err(err).Msg("Error scanning product ID")
			return err
		}
		productIDs = append(productIDs, id)
	}

	if err := rows.Err(); err != nil {
		log.Error().Err(err).Msg("Error iterating over product rows")
		return err
	}

	// Collect all aliases with their product IDs
	type aliasEntry struct {
		id        string
		productID string
	}
	var allAliases []aliasEntry

	for _, productID := range productIDs {
		if prodData, exists := allData.Products[productID]; exists {
			for _, alias := range prodData.Aliases {
				allAliases = append(allAliases, aliasEntry{
					id:        alias,
					productID: productID,
				})
			}
		}
	}

	// Sort aliases by id using DuckDB
	// First insert all data into a temporary table, then insert sorted
	_, err = db.Exec(`CREATE TEMP TABLE IF NOT EXISTS aliases_temp (
			id TEXT,
			product_id TEXT
		)`)
	if err != nil {
		log.Error().Err(err).Msg("Error creating aliases_temp table")
		return err
	}

	for _, entry := range allAliases {
		_, err = db.Exec(`INSERT INTO aliases_temp (id, product_id) VALUES (?, ?)`,
			entry.id,
			entry.productID,
		)
		if err != nil {
			log.Error().Err(err).Msgf("Error inserting alias %s into temp table", entry.id)
		}
	}

	// Insert from temp table sorted by id
	_, err = db.Exec(`INSERT INTO aliases (id, product_id) 
		SELECT id, product_id FROM aliases_temp ORDER BY id`)
	if err != nil {
		log.Error().Err(err).Msg("Error inserting sorted aliases")
		return err
	}

	log.Info().Msg("Created and populated \"aliases\" table")

	return nil
}

func createProductIdentifiersTable(db *sql.DB, allData *productDataMap, skipIntegrity bool) error {
	tmpl := template.Must(template.New("product_identifiers").Parse(`CREATE TABLE IF NOT EXISTS product_identifiers (
		product_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		identifier_type TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		identifier_value TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}{{if not .SkipIntegrity}},
		PRIMARY KEY (product_id, identifier_type, identifier_value),
		FOREIGN KEY (product_id) REFERENCES products(id){{end}}
	)`))

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
		log.Error().Err(err).Msg("Error executing template for 'product_identifiers' table")
		return err
	}

	// Create 'product_identifiers' table if not exists
	_, err := db.Exec(buf.String())
	if err != nil {
		log.Error().Err(err).Msg("Error creating 'product_identifiers' table")
		return err
	}

	// Add comment to 'product_identifiers' table
	_, err = db.Exec(`COMMENT ON TABLE product_identifiers IS '` + CommentTableProductIdentifiers + `'`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comment to 'product_identifiers' table")
		return err
	}

	// Add comments to 'product_identifiers' table columns
	_, err = db.Exec(`
		COMMENT ON COLUMN product_identifiers.product_id IS '` + CommentColProductIdentifiersProductID + `';
		COMMENT ON COLUMN product_identifiers.identifier_type IS '` + CommentColProductIdentifiersType + `';
		COMMENT ON COLUMN product_identifiers.identifier_value IS '` + CommentColProductIdentifiersValue + `';
	`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comments to 'product_identifiers' columns")
		return err
	}

	// Get product IDs from the products table
	rows, err := db.Query(`SELECT id FROM products`)
	if err != nil {
		log.Error().Err(err).Msg("Error querying products from database")
		return err
	}
	defer func() {
		if err := rows.Close(); err != nil {
			log.Error().Err(err).Msg("Error closing rows")
		}
	}()

	var productIDs []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			log.Error().Err(err).Msg("Error scanning product ID")
			return err
		}
		productIDs = append(productIDs, id)
	}

	if err := rows.Err(); err != nil {
		log.Error().Err(err).Msg("Error iterating over product rows")
		return err
	}

	// Collect all product identifiers
	type identifierEntry struct {
		productID       string
		identifierType  string
		identifierValue string
	}
	var allIdentifiers []identifierEntry

	for _, productID := range productIDs {
		if prodData, exists := allData.Products[productID]; exists {
			for _, identifier := range prodData.Identifiers {
				// Special handling for repology identifiers - store full URL
				identifierValue := identifier.ID
				if identifier.Type == "repology" {
					identifierValue = "repology:" + identifier.ID
				}

				allIdentifiers = append(allIdentifiers, identifierEntry{
					productID:       productID,
					identifierType:  identifier.Type,
					identifierValue: identifierValue,
				})
			}
		}
	}

	// Sort product identifiers by product_id using DuckDB
	// First insert all data into a temporary table, then insert sorted
	_, err = db.Exec(`CREATE TEMP TABLE IF NOT EXISTS product_identifiers_temp (
			product_id TEXT,
			identifier_type TEXT,
			identifier_value TEXT
		)`)
	if err != nil {
		log.Error().Err(err).Msg("Error creating product_identifiers_temp table")
		return err
	}

	for _, entry := range allIdentifiers {
		_, err = db.Exec(`INSERT INTO product_identifiers_temp (product_id, identifier_type, identifier_value) VALUES (?, ?, ?)`,
			entry.productID,
			entry.identifierType,
			entry.identifierValue,
		)
		if err != nil {
			log.Error().Err(err).Msgf("Error inserting identifier into temp table")
		}
	}

	// Insert from temp table sorted by product_id
	_, err = db.Exec(`INSERT INTO product_identifiers (product_id, identifier_type, identifier_value) 
		SELECT product_id, identifier_type, identifier_value FROM product_identifiers_temp ORDER BY product_id`)
	if err != nil {
		log.Error().Err(err).Msg("Error inserting sorted product identifiers")
		return err
	}

	log.Info().Msg("Created and populated \"product_identifiers\" table")

	return nil
}

func createTagsTable(db *sql.DB, allTags map[string]utilities.Tag, skipIntegrity bool) error {
	tmpl := template.Must(template.New("tags").Parse(`CREATE TABLE IF NOT EXISTS tags (
		id TEXT{{if not .SkipIntegrity}} PRIMARY KEY{{end}},
		uri TEXT{{if not .SkipIntegrity}} UNIQUE NOT NULL{{end}},
		www TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}
	)`))

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
		log.Error().Err(err).Msg("Error executing template for 'tags' table")
		return err
	}

	// Create 'tags' table if not exists
	_, err := db.Exec(buf.String())
	if err != nil {
		log.Error().Err(err).Msg("Error creating 'tags' table")
		return err
	}

	// Add comment to 'tags' table
	_, err = db.Exec(`COMMENT ON TABLE tags IS '` + CommentTableTags + `'`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comment to 'tags' table")
		return err
	}

	// Add comments to 'tags' table columns
	_, err = db.Exec(`
		COMMENT ON COLUMN tags.id IS '` + CommentColTagsID + `';
		COMMENT ON COLUMN tags.uri IS '` + CommentColTagsURI + `';
		COMMENT ON COLUMN tags.www IS '` + CommentColTagsWWW + `';
	`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comments to 'tags' columns")
		return err
	}

	// Collect all tags
	type tagEntry struct {
		id  string
		uri string
		www string
	}
	var allTagsSlice []tagEntry

	for _, tag := range allTags {
		allTagsSlice = append(allTagsSlice, tagEntry{
			id:  tag.Name,
			uri: tag.Uri,
			www: "https://endoflife.date/tags/" + tag.Name,
		})
	}

	// Sort tags by id using DuckDB
	// First insert all data into a temporary table, then insert sorted
	_, err = db.Exec(`CREATE TEMP TABLE IF NOT EXISTS tags_temp (
			id TEXT,
			uri TEXT,
			www TEXT
		)`)
	if err != nil {
		log.Error().Err(err).Msg("Error creating tags_temp table")
		return err
	}

	for _, entry := range allTagsSlice {
		_, err = db.Exec(`INSERT INTO tags_temp (id, uri, www) VALUES (?, ?, ?)`,
			entry.id,
			entry.uri,
			entry.www,
		)
		if err != nil {
			log.Error().Err(err).Msgf("Error inserting tag %s into temp table", entry.id)
		}
	}

	// Insert from temp table sorted by id
	_, err = db.Exec(`INSERT INTO tags (id, uri, www) 
		SELECT id, uri, www FROM tags_temp ORDER BY id`)
	if err != nil {
		log.Error().Err(err).Msg("Error inserting sorted tags")
		return err
	}

	log.Info().Msg("Created and populated \"tags\" table")

	return nil
}

func createCategoriesTable(db *sql.DB, allCategories map[string]utilities.Category, skipIntegrity bool) error {
	tmpl := template.Must(template.New("categories").Parse(`CREATE TABLE IF NOT EXISTS categories (
		id TEXT{{if not .SkipIntegrity}} PRIMARY KEY{{end}},
		uri TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}
	)`))

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
		log.Error().Err(err).Msg("Error executing template for 'categories' table")
		return err
	}

	// Create 'categories' table if not exists
	_, err := db.Exec(buf.String())
	if err != nil {
		log.Error().Err(err).Msg("Error creating 'categories' table")
		return err
	}

	// Add comment to 'categories' table
	_, err = db.Exec(`COMMENT ON TABLE categories IS '` + CommentTableCategories + `'`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comment to 'categories' table")
		return err
	}

	// Add comments to 'categories' table columns
	_, err = db.Exec(`
		COMMENT ON COLUMN categories.id IS '` + CommentColCategoriesID + `';
		COMMENT ON COLUMN categories.uri IS '` + CommentColCategoriesURI + `';
	`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comments to 'categories' columns")
		return err
	}

	// Collect all categories
	type categoryEntry struct {
		id  string
		uri string
	}
	var allCategoriesSlice []categoryEntry

	for _, category := range allCategories {
		allCategoriesSlice = append(allCategoriesSlice, categoryEntry{
			id:  category.Name,
			uri: category.Uri,
		})
	}

	// Sort categories by id using DuckDB
	// First insert all data into a temporary table, then insert sorted
	_, err = db.Exec(`CREATE TEMP TABLE IF NOT EXISTS categories_temp (
			id TEXT,
			uri TEXT
		)`)
	if err != nil {
		log.Error().Err(err).Msg("Error creating categories_temp table")
		return err
	}

	for _, entry := range allCategoriesSlice {
		_, err = db.Exec(`INSERT INTO categories_temp (id, uri) VALUES (?, ?)`,
			entry.id,
			entry.uri,
		)
		if err != nil {
			log.Error().Err(err).Msgf("Error inserting category %s into temp table", entry.id)
		}
	}

	// Insert from temp table sorted by id
	_, err = db.Exec(`INSERT INTO categories (id, uri) 
		SELECT id, uri FROM categories_temp ORDER BY id`)
	if err != nil {
		log.Error().Err(err).Msg("Error inserting sorted categories")
		return err
	}

	log.Info().Msg("Created and populated \"categories\" table")

	return nil
}

func createProductTagsTable(db *sql.DB, allData *productDataMap, skipIntegrity bool) error {
	tmpl := template.Must(template.New("product_tags").Parse(`CREATE TABLE IF NOT EXISTS product_tags (
		product_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
		tag_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}{{if not .SkipIntegrity}},
		PRIMARY KEY (product_id, tag_id),
		FOREIGN KEY (product_id) REFERENCES products(id),
		FOREIGN KEY (tag_id) REFERENCES tags(id){{end}}
	)`))

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
		log.Error().Err(err).Msg("Error executing template for 'product_tags' table")
		return err
	}

	// Create 'product_tags' table if not exists
	_, err := db.Exec(buf.String())
	if err != nil {
		log.Error().Err(err).Msg("Error creating 'product_tags' table")
		return err
	}

	// Add comment to 'product_tags' table
	_, err = db.Exec(`COMMENT ON TABLE product_tags IS '` + CommentTableProductTags + `'`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comment to 'product_tags' table")
		return err
	}

	// Add comments to 'product_tags' table columns
	_, err = db.Exec(`
		COMMENT ON COLUMN product_tags.product_id IS '` + CommentColProductTagsProductID + `';
		COMMENT ON COLUMN product_tags.tag_id IS '` + CommentColProductTagsTagID + `';
	`)
	if err != nil {
		log.Error().Err(err).Msg("Error adding comments to 'product_tags' columns")
		return err
	}

	// Collect all product-tag relationships
	type productTagEntry struct {
		productID string
		tagID     string
	}
	var allProductTags []productTagEntry

	for _, prodData := range allData.Products {
		for _, tag := range prodData.Tags {
			allProductTags = append(allProductTags, productTagEntry{
				productID: prodData.Name,
				tagID:     tag.Name,
			})
		}
	}

	// Sort product-tag relationships by product_id using DuckDB
	// First insert all data into a temporary table, then insert sorted
	_, err = db.Exec(`CREATE TEMP TABLE IF NOT EXISTS product_tags_temp (
			product_id TEXT,
			tag_id TEXT
		)`)
	if err != nil {
		log.Error().Err(err).Msg("Error creating product_tags_temp table")
		return err
	}

	for _, entry := range allProductTags {
		_, err = db.Exec(`INSERT INTO product_tags_temp (product_id, tag_id) VALUES (?, ?)`,
			entry.productID,
			entry.tagID,
		)
		if err != nil {
			log.Error().Err(err).Msgf("Error inserting product-tag into temp table")
		}
	}

	// Insert from temp table sorted by product_id
	_, err = db.Exec(`INSERT INTO product_tags (product_id, tag_id) 
		SELECT product_id, tag_id FROM product_tags_temp ORDER BY product_id`)
	if err != nil {
		log.Error().Err(err).Msg("Error inserting sorted product-tags")
		return err
	}

	log.Info().Msg("Created and populated \"product_tags\" table")

	return nil
}

// createIndexes creates indexes on foreign key columns for optimal join performance
func createIndexes(db *sql.DB) error {
	log.Info().Msg("Creating indexes on foreign key columns...")

	indexes := []struct {
		name  string
		query string
	}{
		// Index on products.category_id (FK to categories)
		{
			name:  "idx_products_category_id",
			query: "CREATE INDEX IF NOT EXISTS idx_products_category_id ON products(category_id)",
		},
		// Index on details.product_id (FK to products)
		{
			name:  "idx_details_product_id",
			query: "CREATE INDEX IF NOT EXISTS idx_details_product_id ON details(product_id)",
		},
		// Index on aliases.product_id (FK to products)
		{
			name:  "idx_aliases_product_id",
			query: "CREATE INDEX IF NOT EXISTS idx_aliases_product_id ON aliases(product_id)",
		},
		// Index on product_identifiers.product_id (FK to products)
		{
			name:  "idx_product_identifiers_product_id",
			query: "CREATE INDEX IF NOT EXISTS idx_product_identifiers_product_id ON product_identifiers(product_id)",
		},
		// Index on product_tags.product_id (FK to products)
		{
			name:  "idx_product_tags_product_id",
			query: "CREATE INDEX IF NOT EXISTS idx_product_tags_product_id ON product_tags(product_id)",
		},
		// Index on product_tags.tag_id (FK to tags)
		{
			name:  "idx_product_tags_tag_id",
			query: "CREATE INDEX IF NOT EXISTS idx_product_tags_tag_id ON product_tags(tag_id)",
		},
	}

	for _, idx := range indexes {
		_, err := db.Exec(idx.query)
		if err != nil {
			log.Error().Err(err).Msgf("Error creating index %s", idx.name)
			return fmt.Errorf("error creating index %s: %w", idx.name, err)
		}
		log.Info().Msgf("Created index: %s", idx.name)
	}

	log.Info().Msg("All foreign key indexes created successfully")
	return nil
}

// duckdbCmd represents the duckdb command
var duckdbCmd = &cobra.Command{
	Use:   "duckdb",
	Short: "Export products data to a DuckDB file",
	Long: `Export all known products and their end-of-life (EOL) metadata into a DuckDB database file.
This command creates a new DuckDB file (default: geol.duckdb) and populates it with
information such as version details, platform info, and comprehensive product lifecycle data.

You can specify the output filename using the --output flag.
If the file already exists, use the --force flag to overwrite it.`,
	Run: func(cmd *cobra.Command, args []string) {
		startTime := time.Now()

		utilities.AnalyzeCacheProductsValidity(cmd)
		dbPath, _ := cmd.Flags().GetString("output")
		currentDBPath = dbPath
		forceDuckDB, _ := cmd.Flags().GetBool("force")
		skipIntegrity, _ := cmd.Flags().GetBool("skip-integrity")
		if _, err := os.Stat(dbPath); err == nil {
			if !forceDuckDB {
				log.Fatal().Msgf("File %s already exists. Use --force to overwrite.", dbPath)
			}
			if err := os.Remove(dbPath); err != nil {
				log.Fatal().Err(err).Msgf("Error removing existing %s file", dbPath)
			}
		}

		// Open or create geol.duckdb at project root
		db, err := sql.Open("duckdb", dbPath)
		if err != nil {
			log.Fatal().Err(err).Msg("Error while creating DuckDB database")
		}
		defer func() {
			if err := db.Close(); err != nil {
				log.Fatal().Err(err).Msg("Error closing DuckDB database")
			}
		}()

		if err := populateDuckDB(cmd, db, skipIntegrity); err != nil {
			cleanupDuckDBFiles()
			log.Fatal().Err(err).Msg("Error populating DuckDB database")
		}

		duration := time.Since(startTime)
		log.Info().Msgf("DuckDB database created successfully at %s (took %v)", dbPath, duration.Round(time.Millisecond))

		log.Info().Msg("You can query the database using the DuckDB CLI or any compatible client.")
		log.Info().Msg("For the best experience, install DuckDB via Homebrew: brew install duckdb")
		log.Info().Msgf("Example CLI command: duckdb %s", dbPath)
		log.Info().Msg("Check https://github.com/davidgasquez/awesome-duckdb for more tools and clients.")
	},
}

// populateDuckDB fetches all data from the API and creates all tables in the given DuckDB database.
// This function is shared by both the duckdb and sqlite export commands.
func populateDuckDB(cmd *cobra.Command, db *sql.DB, skipIntegrity bool) error {
	allProductsData, err := fetchAllProductData(cmd)
	if err != nil {
		return fmt.Errorf("error fetching product data from API: %w", err)
	}

	allTags, err := fetchAllTags()
	if err != nil {
		return fmt.Errorf("error fetching tags from API: %w", err)
	}

	allCategories, err := fetchAllCategories()
	if err != nil {
		return fmt.Errorf("error fetching categories from API: %w", err)
	}

	if err := createTagsTable(db, allTags, skipIntegrity); err != nil {
		return fmt.Errorf("error creating 'tags' table: %w", err)
	}
	if err := createCategoriesTable(db, allCategories, skipIntegrity); err != nil {
		return fmt.Errorf("error creating 'categories' table: %w", err)
	}
	if err := createProductsTable(db, allProductsData, skipIntegrity); err != nil {
		return fmt.Errorf("error creating 'products' table: %w", err)
	}
	if err := createProductsDescriptionsTable(db, allProductsData, skipIntegrity); err != nil {
		return err
	}
	if err := createTempDetailsTable(db, allProductsData); err != nil {
		return fmt.Errorf("error creating 'details_temp' table: %w", err)
	}
	if err := createDetailsTable(db, skipIntegrity); err != nil {
		return fmt.Errorf("error creating 'details' table: %w", err)
	}
	if err := createAliasesTable(db, allProductsData, skipIntegrity); err != nil {
		return fmt.Errorf("error creating 'aliases' table: %w", err)
	}
	if err := createProductIdentifiersTable(db, allProductsData, skipIntegrity); err != nil {
		return fmt.Errorf("error creating 'product_identifiers' table: %w", err)
	}
	if err := createProductTagsTable(db, allProductsData, skipIntegrity); err != nil {
		return fmt.Errorf("error creating 'product_tags' table: %w", err)
	}
	if err := createAboutTable(db); err != nil {
		return fmt.Errorf("error creating 'about' table: %w", err)
	}

	// Create indexes on foreign key columns
	if err := createIndexes(db); err != nil {
		return fmt.Errorf("error creating indexes: %w", err)
	}

	return nil
}

func init() {
	ExportCmd.AddCommand(duckdbCmd)
	duckdbCmd.Flags().StringP("output", "o", "geol.duckdb", "Output DuckDB database file path")
	duckdbCmd.Flags().BoolP("force", "f", false, "Overwrites the DuckDB database file if it already exists")
	duckdbCmd.Flags().Bool("skip-integrity", false, "Create tables without constraints (no PRIMARY KEY, FOREIGN KEY, NOT NULL, or UNIQUE)")
}
