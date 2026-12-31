BUILD := build

.PHONY: build test accept clean release deploy

build:
	@mkdir -p $(BUILD)/hooks $(BUILD)/tests
	go build -tags "$(TAGS)" -o $(BUILD)/commit-gate ./cmd/cg
	@for h in $$($(BUILD)/commit-gate hook-names); do ln -sf ../commit-gate $(BUILD)/hooks/$$h; done
	@ln -sf commit-gate $(BUILD)/precheck
	@ln -sf commit-gate $(BUILD)/postcheck
	@ln -sf commit-gate $(BUILD)/sessioncheck
	@for f in tests/*; do ln -sf "../../$$f" "$(BUILD)/$$f"; done

test:
	go test ./...

# The acceptance build answers its own confirmations (DESIGN.md, Tests), so it
# is kept apart from the build that is installed.
accept: BUILD := build-accept
accept: TAGS := testconfirm
accept: build
	CG_TEST_CONFIRM=y bash $(BUILD)/tests/run-all.sh

clean:
	rm -rf $(BUILD) build-accept

# make release VERSION=<tag> (docs/operation.md, Release).
release:
	@go run ./cmd/release "$(VERSION)"

# make deploy [HOST=<host>] (docs/operation.md, Deploy): without HOST, every host in
# deploy.hosts. The deploy authorization is checked before Go runs, since the
# go command writes under the home directory and a refused deploy changes
# nothing; cmd/deploy consumes it.
deploy:
	@test -e "$$(git rev-parse --git-common-dir)/commit-gate/deploy-token" || \
	  { echo "make deploy: no deploy authorization in this clone; the user runs commit-gate approve-deploy here first" >&2; exit 1; }
	@go run ./cmd/deploy $(HOST)
