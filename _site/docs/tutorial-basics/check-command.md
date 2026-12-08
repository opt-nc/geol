---
sidebar_position: 3
---

# ✅ Check Products

Use the `geol check` command to identify products that are approaching or past their end-of-life (EOL) date.

**geol** reads your `.geol.yaml` file and reports support status, warnings, and EOL dates for the products you monitor.

## ❓ Get Help

Display help and available options for the `check` command.

```bash
geol help check
```

## ⚙️ Initialize a Configuration File

:::note

Run the following command from the directory where you want to create your `.geol.yaml` file.

:::

```bash
geol check init
```

Edit the generated `.geol.yaml` file to define the products you want to monitor.

### Example Configuration

```yaml
app_name: MySuperApp

stack:
  - name: ubuntu
    version: "25.10"
    id_eol: ubuntu

  - name: java temurin
    version: "21"
    id_eol: eclipse-temurin

  - name: non-existent-product
    version: "1.0"
    id_eol: non-existent-product
    skip: true
```

:::info

Products marked with `skip: true` are ignored during the analysis.

:::

## 🔍 Check Your Stack

Run the following command to analyze all products defined in your configuration file:

```bash
geol check
```

**geol** displays the support status, warnings, and end-of-life information for each product.

## ⚡ Check a Stack Without a File

For quick checks (terminal, CI one-liners, agents), pass components as `<id_eol>@<version>` arguments:

```bash
geol check postgresql@14 nodejs@22 debian@13
geol check postgres@14 node@22 --app-name shop   # aliases work, --app-name sets the report title
geol check postgresql@14 nodejs@22 --json        # same outputs and flags as with a file
```

Arguments and `--file` are mutually exclusive, and no `.geol.yaml` is read. Per-component options (`lts_strategy`, `always-latest`, `skip`, `manual_eol`) require the YAML file. To write the equivalent file:

```bash
geol check init postgresql@14 nodejs@22
```

## 🚦 Exit codes and unknown components

A component that cannot be checked (wrong `id_eol`, version not found, API error) never aborts the audit. It is reported with the `UNKNOWN` status, an `error` (`product_not_found`, `version_not_found` or `api_error`) and, when geol knows the fix, a `did_you_mean` suggestion (geol suggests, it never rewrites your file). `UNKNOWN` components are excluded from the stack score, which reports how many were `unchecked`. CSV and Parquet outputs gain the `error_type` and `did_you_mean` columns.

| Exit code | Meaning |
|-----------|---------|
| `0` | All components checked, no violation (or EOL found without `--strict`) |
| `1` | Violations with `--strict`, or file-level error (missing file, invalid YAML, bad flag) |
| `2` | At least one component is `UNKNOWN` (incomplete audit), with or without `--strict`; takes precedence over `1` |

## 🚨 Use Strict Mode

Enable strict mode to return a non-zero exit code when at least one product has reached its end-of-life date.

```bash
geol check --strict
```

To display the command exit status:

```bash
echo $?
```

:::warning

A non-zero exit code indicates that at least one product is no longer supported.

:::

## 📅 Check a Stack at a Specific Date

By default, **geol** evaluates products using today's date.

Use the `-d` or `--date` option to analyze your stack at a specific point in time.

```bash
geol check --date 2028-01-01
```

or

```bash
geol check -d 2028-01-01
```

:::info

The specified date can be in the future or in the past.

:::