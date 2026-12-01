# Future brief: Build with AI

Recorded from the user's Recipe editor feedback on 17 November 2026. This is a future product brief; no AI integration is part of the R20 canvas and toolbar pass.

The user subsequently authorized the portable assistance workflow in R21. Its implemented behavior is described in [Portable Recipe assistance](080-RECIPE-AI-ASSISTANCE.md). The original brief below remains as historical context; no provider integration was introduced.

Gateway could offer an export or copy action that packages the current public recipe metadata specification, the current recipe where appropriate, and actionable constraints as context for the user's choice of external AI assistant. The user would take this package to that assistant and bring the returned JSON back to Gateway.

The package should explain the accepted document shape, available operations and ports, executable semantics, type and resource constraints, and applicable validation errors. It should request JSON-only output suitable for import. That instruction is a request to the external assistant, never evidence that its response is valid.

Gateway must parse and independently validate all returned data locally, including schema, bounds, types, graph connections, executable consistency, dependencies and admission constraints. Invalid output should produce actionable local diagnostics. Importing or validating a response must not itself start indexing or authorize execution. The user should retain review and save controls before any separately reviewed run.

Provider integrations, automatic AI calls, credentials, model selection, prompt submission and execution are not implemented or specified for this pass. Themes and the deferred 0.8.1 interface modules remain outside this work.
