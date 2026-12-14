.PHONY: test lint demo

test:
	test -z "$$(gofmt -l plugin tests examples)"
	go vet ./...
	cd examples/shop && go vet ./...
	go test -race ./...

lint:
	claude plugin validate ./plugin --strict
	claude plugin validate . --strict

# The example has findings on purpose, so the first run exits 1.
demo:
	go run ./plugin/scripts --dir examples/shop || test $$? -eq 1
	go run ./plugin/scripts --dir examples/shop ./cart/...
