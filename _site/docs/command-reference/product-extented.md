---
sidebar_position: 10
---

# 📋 product extended

Display extended lifecycle information for a product.

## 🖥️ Usage

```bash
geol product extended [product]
```

## 📄 Description

The `extended` subcommand displays detailed release information for a product tracked by endoflife.date.

Unlike `product describe`, which provides a summary, `product extended` shows multiple product releases and their lifecycle information.

By default, the latest 10 releases are displayed, whatever the output format. Use `--all` (or `-n 0`) to display every release, or `-n <count>` to display the latest `<count>` releases. `--all` and `-n` cannot be combined.

With `--json`, each product carries `shown` and `total` fields telling how many releases are output out of how many exist, so a truncated list is never mistaken for a complete one. A warning on stderr also suggests `--all` when the list is cut.

This command is particularly useful when planning upgrades, migrations, or lifecycle reviews.

## 💡 Example

Display extended lifecycle information for Golang:

```bash
geol product extended golang
```

Display every release of MySQL, or only the latest 15:

```bash
geol product extended mysql --all
geol product extended mysql -n 15
```

Export every release as JSON:

```bash
geol product extended mysql --all --json | jq '.[0] | {shown, total}'
```

## ⚙️ Options

| Option | Description |
|--------|-------------|
| `-a, --all` | Display every release (alias of `-n 0`) |
| `-n, --number` | Number of latest releases to display (default: 10, `0` for all) |
| `--json` | Output results in JSON format |


## 📸 Example Output

```bash
geol product extended golang
```

<!--![Output of the geol product extended command](./img/product-extended-golang.png)-->

<!--*Output of the `geol product extended golang` command.*-->

## 📊 Available Information

Depending on the selected product, the output may include:

- Release version
- Release date
- End-of-life date
- Support status
- Lifecycle phase

The information is retrieved from the endoflife.date dataset.

## 🔍 Why Use Extended Output?

Use `product extended` when you need more than a simple product summary.

Typical use cases include:

- Reviewing release history
- Comparing supported versions
- Planning migrations
- Identifying versions approaching end-of-life
- Preparing upgrade roadmaps

:::tip

Use `product describe` when you only need a quick overview of a product.

Use `product extended` when you need detailed lifecycle information across multiple releases.

:::

## ✅ Common Use Cases

Use this command to:

- Review release history
- Analyze lifecycle trends
- Compare product versions
- Identify supported releases
- Prepare upgrade and migration plans

## 📚 Related Commands

- `product describe`
- `check`
- `list products`