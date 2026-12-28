package exports

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"text/template"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"
	_ "github.com/mattn/go-sqlite3"
	"github.com/phuslu/log"
	"github.com/spf13/cobra"

	"github.com/opt-nc/geol/v2/utilities"
)

// sqliteCmd represents the sqlite command
var sqliteCmd = &cobra.Command{
	Use:   "sqlite",
	Short: "Export products data to a SQLite file",
	Long: `Export all known products and their end-of-life (EOL) metadata into a SQLite database file.
This command creates a new SQLite file (default: geol.sqlite) by first generating a DuckDB
database and then converting it to SQLite format, ensuring compatibility with SQLite tools.

You can specify the output filename using the --output flag.
If the file already exists, use the --force flag to overwrite it.`,
	Run: func(cmd *cobra.Command, args []string) {
		startTime := time.Now()

		utilities.AnalyzeCacheProductsValidity(cmd)
		sqlitePath, _ := cmd.Flags().GetString("output")
		forceSQLite, _ := cmd.Flags().GetBool("force")
		skipIntegrity, _ := cmd.Flags().GetBool("skip-integrity")

		if _, err := os.Stat(sqlitePath); err == nil {
			if !forceSQLite {
				log.Fatal().Msgf("File %s already exists. Use --force to overwrite.", sqlitePath)
			}
			if err := os.Remove(sqlitePath); err != nil {
				log.Fatal().Err(err).Msgf("Error removing existing %s file", sqlitePath)
			}
		}

		// Create temporary DuckDB file in user config directory
		configDir, err := os.UserConfigDir()
		if err != nil {
			log.Fatal().Err(err).Msg("Error getting user config directory")
		}
		geolConfigDir := filepath.Join(configDir, "geol")
		if err := os.MkdirAll(geolConfigDir, 0o755); err != nil {
			log.Fatal().Err(err).Msg("Error creating geol config directory")
		}
		tempDuckDB := filepath.Join(geolConfigDir, "geol_export.duckdb.tmp")

		// Populate DuckDB then export to SQLite, cleaning up DuckDB resources before FK step
		if err := buildDuckDBAndExportToSQLite(cmd, tempDuckDB, sqlitePath, skipIntegrity); err != nil {
			log.Fatal().Err(err).Msg("Error building DuckDB and exporting to SQLite")
		}

		// Clean up temporary DuckDB files
		for _, f := range []string{tempDuckDB, tempDuckDB + ".wal"} {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				log.Warn().Err(err).Msgf("Error removing temporary file %s", f)
			}
		}

		// Only add foreign key constraints if not skipping integrity
		if !skipIntegrity {
			log.Info().Msg("Adding foreign key constraints to SQLite...")

			// Add foreign key constraints to SQLite (mirrors add_fk.sql)
			if err := addSQLiteForeignKeys(sqlitePath); err != nil {
				log.Fatal().Err(err).Msg("Error adding foreign key constraints to SQLite")
			}

			// Create indexes on foreign key columns
			if err := createSQLiteIndexes(sqlitePath); err != nil {
				log.Fatal().Err(err).Msg("Error creating indexes on SQLite foreign keys")
			}
		}

		duration := time.Since(startTime)
		log.Info().Msgf("SQLite database created successfully at %s (took %v)", sqlitePath, duration.Round(time.Millisecond))
		log.Info().Msg("You can query the database using SQLite CLI or any compatible client.")
		log.Info().Msgf("Example CLI command: sqlite3 %s", sqlitePath)
	},
}

// buildDuckDBAndExportToSQLite creates a temporary DuckDB, populates it, and exports to SQLite.
// The DuckDB connection is closed before returning so the caller can safely open the SQLite file.
func buildDuckDBAndExportToSQLite(cmd *cobra.Command, tempDuckDB, sqlitePath string, skipIntegrity bool) error {
	log.Info().Msg("Creating temporary DuckDB database...")

	db, err := sql.Open("duckdb", tempDuckDB)
	if err != nil {
		return fmt.Errorf("error creating temporary DuckDB database: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn().Err(err).Msg("Error closing DuckDB database")
		}
	}()

	if err := populateDuckDB(cmd, db, skipIntegrity); err != nil {
		return err
	}

	log.Info().Msg("Converting DuckDB to SQLite...")

	// Export to SQLite using the DuckDB sqlite extension (mirrors export_complete.sql)
	return exportDuckDBToSQLite(db, sqlitePath, skipIntegrity)
}

// exportDuckDBToSQLite exports the DuckDB database to SQLite using the DuckDB sqlite extension.
// Tables are created with proper PRIMARY KEY and UNIQUE constraints (mirrors export_complete.sql).
func exportDuckDBToSQLite(db *sql.DB, sqlitePath string, skipIntegrity bool) error {
	if _, err := db.Exec("INSTALL sqlite; LOAD sqlite;"); err != nil {
		return fmt.Errorf("error loading SQLite extension: %w", err)
	}

	if _, err := db.Exec(fmt.Sprintf("ATTACH '%s' AS sqlite_db (TYPE SQLITE)", sqlitePath)); err != nil {
		return fmt.Errorf("error attaching SQLite database: %w", err)
	}

	// Define table templates
	tableTemplates := []string{
		`CREATE TABLE sqlite_db.categories(
			id TEXT{{if not .SkipIntegrity}} PRIMARY KEY{{end}},
			uri TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}
		)`,
		`CREATE TABLE sqlite_db.tags(
			id TEXT{{if not .SkipIntegrity}} PRIMARY KEY{{end}},
			uri TEXT{{if not .SkipIntegrity}} UNIQUE NOT NULL{{end}},
			www TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}
		)`,
		`CREATE TABLE sqlite_db.about(
			git_version TEXT NOT NULL,
			git_commit TEXT NOT NULL,
			go_version TEXT NOT NULL,
			platform TEXT NOT NULL,
			github_url TEXT NOT NULL,
			generated_at TEXT NOT NULL,
			generated_at_tz TEXT NOT NULL
		)`,
		`CREATE TABLE sqlite_db.products(
			id TEXT{{if not .SkipIntegrity}} PRIMARY KEY NOT NULL{{end}},
			label TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			category_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			uri TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}
		)`,
		`CREATE TABLE sqlite_db.products_descriptions(
			product_id TEXT{{if not .SkipIntegrity}} NOT NULL UNIQUE{{end}},
			description_md TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}
		)`,
		`CREATE TABLE sqlite_db.aliases(
			id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			product_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}{{if not .SkipIntegrity}},
			PRIMARY KEY(id, product_id){{end}}
		)`,
		`CREATE TABLE sqlite_db.details(
			product_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			release_cycle TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			is_lts INTEGER{{if not .SkipIntegrity}} NOT NULL{{end}},
			release_date TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			latest TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			latest_release_date TEXT,
			eol_date TEXT{{if not .SkipIntegrity}},
			PRIMARY KEY(product_id, release_cycle){{end}}
		)`,
		`CREATE TABLE sqlite_db.product_identifiers(
			product_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			identifier_type TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			identifier_value TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}{{if not .SkipIntegrity}},
			PRIMARY KEY(product_id, identifier_type, identifier_value){{end}}
		)`,
		`CREATE TABLE sqlite_db.product_tags(
			product_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}},
			tag_id TEXT{{if not .SkipIntegrity}} NOT NULL{{end}}{{if not .SkipIntegrity}},
			PRIMARY KEY(product_id, tag_id){{end}}
		)`,
	}

	// Execute table creation templates
	for i, tmplStr := range tableTemplates {
		tmpl, err := template.New(fmt.Sprintf("table_%d", i)).Parse(tmplStr)
		if err != nil {
			return fmt.Errorf("error parsing table template %d: %w", i, err)
		}

		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, struct{ SkipIntegrity bool }{skipIntegrity}); err != nil {
			return fmt.Errorf("error executing table template %d: %w", i, err)
		}

		if _, err := db.Exec(buf.String()); err != nil {
			return fmt.Errorf("error creating SQLite table %d: %w", i, err)
		}
	}

	// Copy data with proper CASTs for timestamp/date columns
	dataInserts := []string{
		`INSERT INTO sqlite_db.about
		SELECT
			git_version, git_commit, go_version, platform, github_url,
			CAST(generated_at AS VARCHAR),
			CAST(generated_at_tz AS VARCHAR)
		FROM main.about`,

		`INSERT INTO sqlite_db.categories
		SELECT id, uri FROM main.categories`,

		`INSERT INTO sqlite_db.tags
		SELECT id, uri, www FROM main.tags`,

		`INSERT INTO sqlite_db.products
		SELECT id, label, category_id, uri FROM main.products`,

		`INSERT INTO sqlite_db.products_descriptions
		SELECT product_id, description_md FROM main.products_descriptions`,

		`INSERT INTO sqlite_db.aliases
		SELECT id, product_id FROM main.aliases`,

		`INSERT INTO sqlite_db.details
		SELECT
			product_id, release_cycle,
			CAST(is_lts AS INTEGER),
			CAST(release_date AS VARCHAR),
			latest,
			CAST(latest_release_date AS VARCHAR),
			CAST(eol_date AS VARCHAR)
		FROM main.details`,

		`INSERT INTO sqlite_db.product_identifiers
		SELECT product_id, identifier_type, identifier_value
		FROM main.product_identifiers`,

		`INSERT INTO sqlite_db.product_tags
		SELECT product_id, tag_id FROM main.product_tags`,
	}

	for _, dml := range dataInserts {
		if _, err := db.Exec(dml); err != nil {
			return fmt.Errorf("error copying data to SQLite: %w", err)
		}
	}

	if _, err := db.Exec("DETACH sqlite_db"); err != nil {
		return fmt.Errorf("error detaching SQLite database: %w", err)
	}

	log.Info().Msg("Data exported to SQLite")
	return nil
}

// addSQLiteForeignKeys reopens the SQLite file and adds foreign key constraints
// using the rename-recreate pattern (mirrors add_fk.sql).
func addSQLiteForeignKeys(sqlitePath string) error {
	db, err := sql.Open("sqlite3", sqlitePath)
	if err != nil {
		return fmt.Errorf("error opening SQLite database: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn().Err(err).Msg("Error closing SQLite database")
		}
	}()

	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("error enabling foreign keys: %w", err)
	}

	fkMigrations := []struct {
		name       string
		statements []string
	}{
		{
			name: "products",
			statements: []string{
				"ALTER TABLE products RENAME TO products_old",
				`CREATE TABLE products(
					id TEXT PRIMARY KEY NOT NULL,
					label TEXT NOT NULL,
					category_id TEXT NOT NULL,
					uri TEXT NOT NULL,
					FOREIGN KEY (category_id) REFERENCES categories(id)
				)`,
				"INSERT INTO products SELECT * FROM products_old",
				"DROP TABLE products_old",
			},
		},
		{
			name: "products_descriptions",
			statements: []string{
				"ALTER TABLE products_descriptions RENAME TO products_descriptions_old",
				`CREATE TABLE products_descriptions(
					-- Rich markdown description of each product, as displayed by 'geol product describe'
					product_id TEXT NOT NULL UNIQUE, -- Product id referencing the products table
					description_md TEXT NOT NULL, -- Markdown description of the product
					FOREIGN KEY (product_id) REFERENCES products(id)
				)`,
				"INSERT INTO products_descriptions SELECT * FROM products_descriptions_old",
				"DROP TABLE products_descriptions_old",
			},
		},
		{
			name: "aliases",
			statements: []string{
				"ALTER TABLE aliases RENAME TO aliases_old",
				`CREATE TABLE aliases(
					id TEXT NOT NULL,
					product_id TEXT NOT NULL,
					PRIMARY KEY(id, product_id),
					FOREIGN KEY (product_id) REFERENCES products(id)
				)`,
				"INSERT INTO aliases SELECT * FROM aliases_old",
				"DROP TABLE aliases_old",
			},
		},
		{
			name: "details",
			statements: []string{
				"ALTER TABLE details RENAME TO details_old",
				`CREATE TABLE details(
					product_id TEXT NOT NULL,
					release_cycle TEXT NOT NULL,
					is_lts INTEGER NOT NULL,
					release_date TEXT NOT NULL,
					latest TEXT NOT NULL,
					latest_release_date TEXT,
					eol_date TEXT,
					PRIMARY KEY(product_id, release_cycle),
					FOREIGN KEY (product_id) REFERENCES products(id)
				)`,
				"INSERT INTO details SELECT * FROM details_old",
				"DROP TABLE details_old",
			},
		},
		{
			name: "product_identifiers",
			statements: []string{
				"ALTER TABLE product_identifiers RENAME TO product_identifiers_old",
				`CREATE TABLE product_identifiers(
					product_id TEXT NOT NULL,
					identifier_type TEXT NOT NULL,
					identifier_value TEXT NOT NULL,
					PRIMARY KEY(product_id, identifier_type, identifier_value),
					FOREIGN KEY (product_id) REFERENCES products(id)
				)`,
				"INSERT INTO product_identifiers SELECT * FROM product_identifiers_old",
				"DROP TABLE product_identifiers_old",
			},
		},
		{
			name: "product_tags",
			statements: []string{
				"ALTER TABLE product_tags RENAME TO product_tags_old",
				`CREATE TABLE product_tags(
					product_id TEXT NOT NULL,
					tag_id TEXT NOT NULL,
					PRIMARY KEY(product_id, tag_id),
					FOREIGN KEY (product_id) REFERENCES products(id),
					FOREIGN KEY (tag_id) REFERENCES tags(id)
				)`,
				"INSERT INTO product_tags SELECT * FROM product_tags_old",
				"DROP TABLE product_tags_old",
			},
		},
	}

	for _, migration := range fkMigrations {
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("error starting transaction for %s: %w", migration.name, err)
		}
		for _, stmt := range migration.statements {
			if _, err := tx.Exec(stmt); err != nil {
				if rbErr := tx.Rollback(); rbErr != nil {
					log.Warn().Err(rbErr).Msgf("Error rolling back transaction for %s", migration.name)
				}
				return fmt.Errorf("error in FK migration for %s: %w", migration.name, err)
			}
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("error committing FK migration for %s: %w", migration.name, err)
		}
		log.Info().Msgf("Added foreign key constraints to \"%s\" table", migration.name)
	}

	return nil
}

// createSQLiteIndexes creates indexes on foreign key columns for optimal join performance
func createSQLiteIndexes(sqlitePath string) error {
	log.Info().Msg("Creating indexes on foreign key columns...")

	db, err := sql.Open("sqlite3", sqlitePath)
	if err != nil {
		return fmt.Errorf("error opening SQLite database: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Warn().Err(err).Msg("Error closing SQLite database")
		}
	}()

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
		if _, err := db.Exec(idx.query); err != nil {
			log.Error().Err(err).Msgf("Error creating index %s", idx.name)
			return fmt.Errorf("error creating index %s: %w", idx.name, err)
		}
		log.Info().Msgf("Created index: %s", idx.name)
	}

	log.Info().Msg("All foreign key indexes created successfully")
	return nil
}

func init() {
	ExportCmd.AddCommand(sqliteCmd)
	sqliteCmd.Flags().StringP("output", "o", "geol.sqlite", "Output SQLite database file path")
	sqliteCmd.Flags().BoolP("force", "f", false, "Overwrites the SQLite database file if it already exists")
	sqliteCmd.Flags().Bool("skip-integrity", false, "Create tables without constraints (no PRIMARY KEY, FOREIGN KEY, NOT NULL, or UNIQUE)")
}
