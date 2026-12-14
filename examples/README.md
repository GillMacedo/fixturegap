# Examples

`shop/` is a made-up Go module, `example.com/shop`, with four common testdata problems:

- `parser/testdata/legacy_header.golden` is left over from a table case that was deleted.
- `render/render_test.go` globs `testdata/cases/*.json`, but the cases are `.yaml`, so the test runs no cases and passes.
- `report/report_test.go` walks `testdata/rows` and keeps names ending in `.csv`, so `march.CSV` is skipped.
- `config/config_test.go` reads `testdata/prod.conf` only when `SHOP_CONFIG_PROD` is set.

`cart/` reads its one fixture and has no problems, and `config/testdata/defaults.conf` is embedded with `//go:embed`. See the main README for fixturegap's output.

    go run ./plugin/scripts --dir examples/shop
    SHOP_CONFIG_PROD=1 go run ./plugin/scripts --dir examples/shop
