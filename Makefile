build:
	go build -trimpath -o bin/cache-keeper ./cmd/cache-keeper
	mkdir -p plugins/codex/bin plugins/claude-code/bin
	cp bin/cache-keeper plugins/codex/bin/
	cp bin/cache-keeper plugins/claude-code/bin/

install-codex: build
	codex plugin marketplace add "$(CURDIR)"
	codex plugin add cache-keeper@cache-keeper-local

install-claude: build
	claude plugin install cache-keeper --marketplace "$(CURDIR)" --scope user

test: build
	go test ./...
	claude plugin validate .claude-plugin/marketplace.json
	claude plugin validate plugins/claude-code
	claude plugin test plugins/claude-code

.PHONY: build test install-codex install-claude
