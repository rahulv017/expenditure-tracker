<!--
Thank you for contributing to expenditure-tracker.

Please fill out the sections below to help reviewers understand the change.
Delete or mark sections as N/A when they do not apply.
-->

## Description

<!--
Provide a concise summary of what this PR changes and why.
Include relevant context, implementation notes, and links to related issues.
-->

## Related Issues

<!-- Link issues with "Closes #123" or "Relates to #123". -->

## Type of Changes

<!-- Mark all that apply. -->

- [ ] Bug fix
- [ ] New feature
- [ ] Breaking change
- [ ] Backward compatibility maintained
- [ ] Documentation update
- [ ] Refactor / code quality
- [ ] Build / Docker / CI / tooling
- [ ] Tests

## Build and Testing

### Build

- [ ] `make build` succeeds and produces `bin/expenditure-tracker`
- [ ] `go build ./...` succeeds for the root module
- [ ] `cd client && go build ./...` succeeds for the generated client module

### Tests

- [ ] `make test` passes
- [ ] `go test ./...` passes
- [ ] `go vet ./...` passes
- [ ] New or updated tests cover the change, or existing tests confirm no regression
- [ ] Manual verification completed where applicable

<!-- Describe the commands run and any manual test results. -->

### Code Review

- [ ] Self-review completed
- [ ] Code follows existing project conventions and patterns
- [ ] Change is focused and contains no unrelated modifications
- [ ] Error handling and edge cases were considered
- [ ] API or schema changes are reflected in `api/openapi.yaml` and regenerated code
- [ ] Documentation (`README.md`, comments) was updated where needed
- [ ] All review comments have been addressed

## Screenshots (if any)

<!--
Add screenshots, GIFs, or terminal output that help reviewers verify the change.
Write "N/A" if the change has no visual impact.
-->

## Additional Context

<!-- Add deployment notes, migration steps, follow-up work, or other context. -->
