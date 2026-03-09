BUILD_DIR=build
API_BINARY=${BUILD_DIR}/api
WORKER_BINARY=${BUILD_DIR}/worker
SANDBOX_BINARY=${BUILD_DIR}/sandbox

$(API_BINARY): 
	mkdir -p $(BUILD_DIR)
	go build -o $(API_BINARY) ./cmd/api

$(WORKER_BINARY): 
	mkdir -p $(BUILD_DIR)
	go build -o $(WORKER_BINARY) ./cmd/worker

$(SANDBOX_BINARY): 
	mkdir -p $(BUILD_DIR)
	go build -o $(SANDBOX_BINARY) ./cmd/sandbox

build: $(API_BINARY) $(WORKER_BINARY) $(SANDBOX_BINARY)

run-api: build
	./$(API_BINARY)

run-worker: build
	./$(WORKER_BINARY)

run-sandbox: build
	./$(SANDBOX_BINARY)

clean:
	rm -rf $(BUILD_DIR)
	rm -rf /tmp/sandbox
