# Portable Recipe assistance (R21)

Open **Recipe → Flow → Build with AI**. Choose **File** to validate or save the draft, or **Output** to test it on a local block.

## Two portable packages

**Build an index** accepts a description of the desired behavior. Preview, Copy package and Save as Markdown assemble that request with the current nested `gateway.recipe` standard, source-scoped capabilities, syntax, types, dependencies, limits and compiled examples. The request is included as a safely delimited JSON string. The external assistant is asked to return only the complete recipe JSON. That instruction is not proof that any returned program is valid or does what the user intended.

**Learn the editor** exports a separate teaching package. It asks the external assistant to guide the user conversationally, one step at a time, using the current canvas controls and constraints. It does not impose JSON-only replies.

The user chooses an external AI product and transfers the Markdown manually. Gateway has no AI-provider integration or credentials and sends nothing to an AI service. The current draft and saved recipes are not automatically included. The local context endpoint accepts neither a user prompt nor query parameters.

## Provenance and limits

Each export identifies its package version, recipe standard version, Gateway version and reference fingerprint. The reference includes current compiler-generated capability data and limits, source bindings, and locally compiled examples. Re-export after updating Gateway. Capability presence does not authorize every source/storage/history/profile combination; local compilation and later execution admission remain authoritative.

Exports fetch current local context each time and fail explicitly for unavailable or unsupported package versions. They are not silently truncated. The UI reports the prepared UTF-8 size. Requests are limited to 64 KiB; returned JSON to 2 MiB. Some external products may impose a smaller input limit. Automatic clipboard copy depends on browser permission; on failure, the complete package is selected for manual copying or Markdown download.

## Bring back JSON safely

Paste or import into **Bring back recipe JSON**, which is separate from the active draft. **Validate returned JSON** uses Gateway's current parser and compiler. Errors include the compiler's locations when available; malformed JSON, code fences, unsupported content, invalid UTF-8 and excessive size are reported without replacing the draft. Editing the response invalidates its prior validation.

After validation, **Use as draft** is a separate action. The existing modified-draft replacement decision is respected, and exact response text is retained, including unrelated namespaces. The result remains unsaved until **Save draft**. Validation and saving do not establish source availability, complete coverage, correct intended behavior, or permission to execute. Adding an index track and reviewing a run remain separate actions.

R21 evidence is under `build/recipe-ai-r21`. The isolated profile preserves the R20 canvas and R19 Indexes progress work. No indexing or historical acquisition is needed for these tools. Themes, 0.8.1 interface modules, release and inscription actions remain outside this pass.
