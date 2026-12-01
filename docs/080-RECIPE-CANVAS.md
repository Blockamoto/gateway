# Recipe canvas and compact toolbar (R20)

This pass consolidates the Recipe, flow, and editor controls into one responsive command bar. File, Recipes, JSON, and Help remain available; Flow, Edit, and Find group the existing mode-specific controls. Node details stay next to the canvas, and viewport controls remain available without adding a stacked toolbar.

Simple projections and event programs accept signed node positions. Event program positions retain their existing layout-offset representation; negative offsets can cross the generated origin. Browser and Go validation use the same finite whole-pixel safety range of ±10,000,000, within practical browser layout precision. This is a serialization limit, not a visible canvas boundary. The viewport pans independently, and Fit derives its view from the graph's current extent.

Node movement, layout saving, panning, zooming, and Fit must preserve executable recipe semantics. Layout changes can produce a new document revision while keeping the semantic hash unchanged. Backend validation remains authoritative. All ports, including table declaration inputs on source nodes, remain represented. Declaration registration, event execution order, and value inputs keep their original graph directions and are visually distinguishable.

The isolated review profile is copied from the preserved R19 profile. It retains the Indexes progress feature and existing two-block native evidence. Headers remain paused and indexing consumers stay off. Editing, validating, and saving the review recipes do not start indexing or acquire blocks.

Focused model, Go, browser, and compiled-asset evidence is recorded under `build/recipe-canvas-r20`. The future external-AI context-package idea is recorded in [its separate brief](080-BUILD-WITH-AI-BRIEF.md); no AI integration, theme work, or deferred 0.8.1 interface work is included.
