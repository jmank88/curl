.PHONY: install
install:
	go install .

.PHONY: testscripts
testscripts: install
	find testdata -name '*.txtar' -exec go tool testscript $(TS_FLAGS) {} +

.PHONY: testscripts-update
testscripts-update:
	$(MAKE) testscripts TS_FLAGS="-u"
