.PHONY: export replay test check
export:
	go run ./cmd/crawler -require-charts

replay:
	go run ./cmd/crawler -mode import -charts data/charts -require-charts -out replay

test:
	go test ./...

check:
	go vet ./...
	go test -race -count=1 ./...
