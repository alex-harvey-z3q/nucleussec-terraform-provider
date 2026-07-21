.PHONY: build fmt test python-help

build:
	go build -o terraform-provider-nucleussec

fmt:
	gofmt -w .
	terraform fmt -recursive .

test:
	go test ./...

python-help:
	python3 tools/nucleusctl.py --help
