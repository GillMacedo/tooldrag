.PHONY: test lint demo

RUN = go run ./plugin/scripts
SNAPS = examples/snapshots

test:
	test -z "$$(gofmt -l plugin tests examples)"
	go vet ./...
	go test -race -count=1 ./...

lint:
	claude plugin validate ./plugin --strict
	claude plugin validate . --strict

# orders has a tool that raises retry, so -fail exits 1 there. ledger and
# temporal must stay quiet under -fail. orders-cut must be refused.
demo:
	$(RUN) -load $(SNAPS)/orders
	$(RUN) -fail -load $(SNAPS)/orders > /dev/null || test $$? -eq 1
	$(RUN) -fail -load $(SNAPS)/ledger
	$(RUN) -fail -load $(SNAPS)/temporal
	sh plugin/scripts/run.sh -load $(SNAPS)/orders-cut > /dev/null || test $$? -eq 3
