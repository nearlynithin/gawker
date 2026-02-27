BUILD_DIR=build
SOURCES=$(wildcard *.go)
BINARY=gawk

$(BUILD_DIR)/$(BINARY): $(SOURCES)
	mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY)

build: $(BUILD_DIR)/$(BINARY)

run: build
	./$(BUILD_DIR)/$(BINARY)

clean:
	rm -rf $(BUILD_DIR)
	rm -rf /tmp/sandbox
