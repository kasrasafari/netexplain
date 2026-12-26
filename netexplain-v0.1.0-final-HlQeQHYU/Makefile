targets := help doctor build run test test-race test-coverage lint security secrets vulnerability benchmark local-check verify cross-build audit-offline release release-check fuzz clean
.DEFAULT_GOAL := help
.PHONY: $(targets)
$(targets):
	@bash scripts/verify.sh $@
