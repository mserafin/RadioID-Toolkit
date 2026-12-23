GOOS = linux
GOARCH ?= amd64
export GOOS GOARCH

API_BINARY = radioid-api-$(GOOS)-$(GOARCH)
DUMPS_BINARY = radioid-dumps-$(GOOS)-$(GOARCH)

.PHONY: all api dumps

all: api dumps

api:
	go build -o $(API_BINARY) ./api/radioid.go

dumps:
	go build -o $(DUMPS_BINARY) ./dumps/radioid.go
