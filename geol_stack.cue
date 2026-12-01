// CUE schema to validate the .geol.yml file
// This schema is intended for validating the YAML file used by the stack command in Geol.
// The fields app_name and app_id are optional, all other fields are required

// geolVersion: the major geol version this file is compatible with
geolVersion: string

// app_name: the name of the report you want as output
app_name?: string

// app_id: an optional identifier for the application
app_id?: string

// defaults: optional values applied to every component of the stack.
defaults?: {
    // warn_days: number of days before EOL at which a component is reported as WARN
    // (nearing EOL). Optional, built-in default is 30.
    // Precedence: --warn-days flag > component warn_days > defaults.warn_days > 30.
    warn_days?: int & >=0
}

stack: [...{
    // name: the name of the product as you want
    // it to appear in the report. For example,
    // use 'Red Hat' if you want a report on RHEL.
    // IMPORTANT: The name field must be UNIQUE across all stack items.
    // If you need to track the same product in different environments,
    // use suffixes like 'traefik-prod' and 'traefik-qual'.
    name: string

    // version: the current version of the product.
    // For example, use '3.25' for Quarkus.
    version: string

    // id_eol: the id of the product on
    // endoflife.date (see https://endoflife.date)
    // https://endoflife.date/{id_eol} needs to exist
    id_eol: string

    // skip: whether to skip this product in EOL checks.
    // Optional field. Defaults to false if not specified.
    // Set to true to exclude this product from checks
    // (e.g., when not yet available in endoflife.date API).
    // Products with skip: true remain in the YAML for tracking
    // but are not checked against the endoflife.date API.
    skip?: bool | *false

    // always-latest: whether this product should always be on the latest version.
    // Optional field. Defaults to false if not specified.
    // Set to true to mark products that your organization requires to be on the latest version.
    // This allows you to get alerts when not using the most recent release
    // and helps enforce up-to-date policies for critical components.
    "always-latest"?: bool | *false

    // lts_strategy: optional LTS enforcement strategy.
    // - "any": requires the version to be any currently active LTS release.
    // - "latest": requires the version to match the latest active LTS release.
    // version is always required; lts_strategy validates it against the LTS policy.
    // If lts_strategy is set but the product has no active LTS versions, the check fails.
    lts_strategy?: "any" | "latest"

    // lts_grace_days: optional grace period (number of days) before failing when a new LTS
    // version is available. Only meaningful when lts_strategy is "latest".
    // If the latest LTS was released less than lts_grace_days days ago, a warning is emitted
    // instead of a check failure, giving teams time to migrate.
    // Example: lts_grace_days: 30 means you have 30 days to upgrade after a new LTS drops.
    lts_grace_days?: int & >=0

    // warn_days: optional per-component override of the number of days before EOL
    // at which this component is reported as WARN (nearing EOL).
    // Overrides defaults.warn_days, but is itself overridden by the --warn-days flag.
    warn_days?: int & >=0
}]
