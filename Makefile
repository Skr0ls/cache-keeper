build:
	go build -trimpath -o bin/cache-keeper ./cmd/cache-keeper
	mkdir -p plugins/codex/bin plugins/claude-code/bin
	cp bin/cache-keeper plugins/codex/bin/
	cp bin/cache-keeper plugins/claude-code/bin/

install-codex: build
	./scripts/install.sh codex

install-claude: build
	./scripts/install.sh claude

test: build
	go test ./...
	claude plugin validate .claude-plugin/marketplace.json
	claude plugin validate plugins/claude-code
	claude plugin test plugins/claude-code

.PHONY: build test install-codex install-claude
