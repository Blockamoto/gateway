'use strict';
(function(root,factory){const api=factory();if(typeof module==='object'&&module.exports)module.exports=api;if(root)root.GatewayRecipeHelpContent=api;})(typeof window==='object'?window:null,function(){
return {
  "version": 1,
  "navigation": {
    "version": 1,
    "roots": [
      {
        "id": "learn",
        "title": "Learn the basics",
        "summary": "Begin with the question your index should answer, learn the parts, then try a small editing exercise.",
        "children": [
          {
            "entry": "start-here"
          },
          {
            "entry": "how-it-fits"
          },
          {
            "entry": "first-index"
          },
          {
            "entry": "glossary"
          }
        ]
      },
      {
        "id": "concepts",
        "title": "Understand the concepts",
        "summary": "Read the ideas behind the document, its input facts, calculated values and saved results before choosing exact fields.",
        "children": [
          {
            "id": "documents",
            "title": "Documents and metadata",
            "summary": "The executable recipe lives in a namespaced document. Inscription metadata adds CBOR types and preservation rules.",
            "children": [
              {
                "entry": "standard"
              },
              {
                "entry": "metadata"
              },
              {
                "entry": "metadata-types"
              }
            ]
          },
          {
            "id": "source-and-storage",
            "title": "Sources, storage and profiles",
            "summary": "Choose the facts you need and the supported contract that determines how results are kept.",
            "children": [
              {
                "entry": "source-choices"
              },
              {
                "entry": "storage"
              },
              {
                "entry": "profiles"
              }
            ]
          },
          {
            "id": "values-and-variables",
            "title": "Values, variables and returned members",
            "summary": "Understand scalar and typed values, temporary bindings, optional data and the shape returned by a calculation.",
            "children": [
              {
                "entry": "expressions"
              },
              {
                "entry": "variables"
              },
              {
                "entry": "structured-results"
              }
            ]
          },
          {
            "id": "program-and-results",
            "title": "Program order, tables and dependencies",
            "summary": "Follow instructions, name the results you retain, and distinguish your own state from evidence supplied by another index.",
            "children": [
              {
                "entry": "operations"
              },
              {
                "entry": "tables"
              },
              {
                "entry": "dependencies"
              }
            ]
          }
        ]
      },
      {
        "id": "build",
        "title": "Build a recipe",
        "summary": "Use the canvas or JSON, follow a checked walkthrough, and learn the controls involved in importing, editing and saving.",
        "children": [
          {
            "id": "canvas-controls",
            "title": "Work on the canvas",
            "summary": "Read cards and named ports, follow connections, and use exact selection when a graph is crowded.",
            "children": [
              {
                "entry": "canvas"
              },
              {
                "entry": "nodes"
              },
              {
                "entry": "ports-wires"
              }
            ]
          },
          {
            "id": "draft-starters",
            "title": "Choose a draft starter",
            "summary": "Compare typed counters, headers, height-keyed complete blocks and hash-keyed bodies before replacing your draft.",
            "children": [
              {
                "entry": "starter-state"
              },
              {
                "entry": "starter-reveals"
              },
              {
                "entry": "starter-headers"
              },
              {
                "entry": "starter-blocks"
              },
              {
                "entry": "starter-bodies"
              }
            ]
          },
          {
            "id": "walkthroughs",
            "title": "Follow a practical walkthrough",
            "summary": "Start with the canvas exercise or transaction list. Inscription filtering adds optional data; Sat FIFO is an advanced stateful read-through.",
            "children": [
              {
                "entry": "tutorial-canvas"
              },
              {
                "entry": "tutorial-bitcoin"
              },
              {
                "entry": "tutorial-inscriptions"
              },
              {
                "entry": "tutorial-sats"
              }
            ]
          },
          {
            "id": "menus",
            "title": "Use the tools pane",
            "summary": "Use File, Edit, Recipes, Flow, Find, JSON, Output, Wizard and Help to create, inspect and save a draft.",
            "children": [
              {
                "entry": "menus-wizard"
              },
              {
                "entry": "menus-file"
              },
              {
                "entry": "menus-edit"
              },
              {
                "entry": "menus-recipes"
              },
              {
                "entry": "menus-flow"
              },
              {
                "entry": "menus-find"
              },
              {
                "entry": "menus-json"
              },
              {
                "entry": "menus-output"
              },
              {
                "entry": "menus-help"
              }
            ]
          },
          {
            "id": "authoring-tools",
            "title": "Inspect metadata and use AI guidance",
            "summary": "Inspect preserved CBOR without treating it as executable code, or prepare portable guidance before validating a returned recipe.",
            "children": [
              {
                "entry": "metadata-inspector"
              },
              {
                "entry": "build-with-ai"
              }
            ]
          }
        ]
      },
      {
        "id": "run",
        "title": "Run and use results",
        "summary": "Separate a valid saved definition from a reviewed run, available data, evaluated coverage and the bounds that can stop work.",
        "children": [
          {
            "entry": "validation"
          },
          {
            "entry": "execution"
          },
          {
            "entry": "limits"
          },
          {
            "entry": "troubleshooting"
          }
        ]
      },
      {
        "id": "reference",
        "title": "Exact reference",
        "summary": "Look up the installed source and language contracts after choosing the concept or task. Every exact binding and signature keeps its own context.",
        "children": [
          {
            "entry": "reference-home"
          },
          {
            "id": "reference-sources",
            "title": "Sources and their contracts",
            "summary": "Choose a source, then its exact history, storage and source profile. Field bindings remain under the contract that actually supplies them.",
            "populate": "sources"
          },
          {
            "id": "reference-functions",
            "title": "Functions by purpose",
            "summary": "Choose the calculation you need, then inspect its supported signatures, arguments, source scopes and returned members.",
            "populate": "functions",
            "functionGroups": [
              {
                "id": "functions-conditions",
                "title": "Compare values and test presence",
                "summary": "Build boolean conditions and distinguish absent or invalid scalar values.",
                "names": [
                  "eq",
                  "not",
                  "and",
                  "or",
                  "present",
                  "valid",
                  "less_equal"
                ]
              },
              {
                "id": "functions-numbers",
                "title": "Calculate exact amounts and numbers",
                "summary": "Use checked unsigned and money arithmetic, bit masks and canonical decimal conversion.",
                "names": [
                  "mul_uint",
                  "bit_and",
                  "add_uint",
                  "sub_uint",
                  "add_money",
                  "sub_money",
                  "decimal_parse",
                  "decimal_format"
                ]
              },
              {
                "id": "functions-bytes-text",
                "title": "Read and transform bytes or text",
                "summary": "Measure, slice, join, find, decode and hash exact bytes; text conversion has explicit encoding rules.",
                "names": [
                  "uint_bytes_le",
                  "bytes_sha256",
                  "bytes_reverse",
                  "bytes_trim_end",
                  "bytes_utf8",
                  "bytes_hex",
                  "bytes_u64_le",
                  "bytes_length",
                  "bytes_ascii",
                  "bytes_slice",
                  "bytes_concat",
                  "bytes_equal",
                  "bytes_find",
                  "bytes_find_fold_ascii",
                  "text_concat",
                  "media_type",
                  "bytes_brotli"
                ]
              },
              {
                "id": "functions-collections",
                "title": "Read and build objects or lists",
                "summary": "Inspect input-defined members and items, combine immutable collections, or read a frozen groups builder.",
                "names": [
                  "object_set",
                  "list_append",
                  "list_concat",
                  "object_find",
                  "get",
                  "list_length",
                  "list_at",
                  "list_contains",
                  "grouped_find"
                ]
              },
              {
                "id": "functions-cbor",
                "title": "Decode and inspect CBOR metadata",
                "summary": "Keep scalar CBOR functions distinct from typed cbor_item results and their exact encoded children.",
                "names": [
                  "cbor.decode",
                  "cbor.key",
                  "cbor.index",
                  "cbor.scalar",
                  "cbor_item"
                ]
              },
              {
                "id": "functions-bitcoin",
                "title": "Identify Bitcoin events and parse scripts",
                "summary": "Construct coordinates, parse script tokens and apply the installed destination, retention or exception rules.",
                "names": [
                  "outpoint",
                  "output_ref",
                  "input_ref",
                  "inscription_ref",
                  "script_token_at",
                  "script_tokens",
                  "destination",
                  "payment_destination",
                  "retains",
                  "bip30_exception"
                ]
              },
              {
                "id": "functions-ranges",
                "title": "Work with ordered sat ranges",
                "summary": "Create, concatenate, split and query the ordered intervals used for FIFO sat tracking.",
                "names": [
                  "range_empty",
                  "range_subsidy",
                  "range_concat",
                  "range_split",
                  "range_value",
                  "range_at"
                ]
              },
              {
                "id": "functions-dependencies",
                "title": "Read a pinned scalar dependency",
                "summary": "Look up declared parent evidence using the supported scalar binding.",
                "names": [
                  "dependency.lookup"
                ]
              }
            ]
          },
          {
            "id": "reference-operations",
            "title": "Instructions and loop bindings",
            "summary": "Read the action that runs on a control path, including returned loop bindings and the streaming builder lifecycle.",
            "populate": "operations"
          },
          {
            "id": "reference-syntax",
            "title": "Document and value grammar",
            "summary": "Inspect the exact object fields for the recipe, scalar and typed programs, graph layout, declared bindings and metadata inspector.",
            "populate": "syntax",
            "groups": [
              {
                "id": "syntax-document",
                "title": "Recipe envelope and tables",
                "summary": "The namespaced executable recipe and its declared result tables.",
                "names": [
                  "gateway.recipe",
                  "table",
                  "note"
                ]
              },
              {
                "id": "syntax-scalar",
                "title": "Scalar expressions and steps",
                "summary": "Scalar event filters, bindings and emitted rows use these expression and step forms.",
                "names": [
                  "scalar_expression",
                  "scalar_step"
                ]
              },
              {
                "id": "syntax-typed",
                "title": "Typed programs, values and ranges",
                "summary": "Typed instruction scopes, expression selectors, literal kinds and exact range boundaries.",
                "names": [
                  "ordered_program",
                  "ordered_instruction",
                  "ordered_instruction_fields",
                  "ordered_expression",
                  "ordered_literal_kinds",
                  "typed_value",
                  "range"
                ]
              },
              {
                "id": "syntax-bindings",
                "title": "Dependency, lookup and export declarations",
                "summary": "Bindings name exact external evidence or an admitted result that another recipe may consume.",
                "names": [
                  "dependency",
                  "lookup",
                  "export"
                ]
              },
              {
                "id": "syntax-graph",
                "title": "Canvas graph serialization",
                "summary": "Graph nodes, port edges and layout metadata inside the document.",
                "names": [
                  "flow",
                  "flow_node",
                  "flow_edge"
                ]
              },
              {
                "id": "syntax-metadata",
                "title": "Metadata inspection requests and results",
                "summary": "The inspector transport, paged tree children, value nodes and summary shapes.",
                "names": [
                  "metadata_request",
                  "metadata_response",
                  "metadata_inspection",
                  "metadata_node",
                  "metadata_child",
                  "metadata_summary"
                ]
              }
            ]
          },
          {
            "id": "reference-canvas",
            "title": "Canvas nodes and ports",
            "summary": "Look up the exact card kind or named port after learning how the graph relationships work.",
            "children": [
              {
                "id": "reference-nodes",
                "title": "Node kinds",
                "summary": "Each current simple or program card has a specific role and serialized identity.",
                "populate": "nodes"
              },
              {
                "id": "reference-ports",
                "title": "Port names and relationships",
                "summary": "A port name identifies the value, execution or declaration relationship at an endpoint.",
                "populate": "ports"
              }
            ]
          },
          {
            "id": "reference-metadata",
            "title": "Metadata actions, types and paths",
            "summary": "Look up the current inspector actions, supported type labels, path forms and transport bounds.",
            "populate": "metadata"
          },
          {
            "id": "reference-bindings",
            "title": "Installed bindings and capability lists",
            "summary": "See the current built-in lookups, checkpoints, step names and conflict choices exposed by the installed catalogue.",
            "populate": "bindings"
          },
          {
            "id": "reference-limits",
            "title": "Compiler and runtime limits",
            "summary": "Each bound states its own unit and scope; a document limit is different from execution, state or metadata accounting.",
            "populate": "limits"
          },
          {
            "id": "reference-other-results",
            "title": "Additional structured results",
            "summary": "Fixed result shapes without a current callable or instruction owner remain discoverable here.",
            "populate": "results"
          },
          {
            "id": "reference-other-tutorials",
            "title": "Additional checked examples",
            "summary": "New checked examples without a matching walkthrough remain available here.",
            "populate": "tutorials"
          }
        ]
      }
    ]
  },
  "articles": [
    {
      "id": "start-here",
      "title": "Start here: a recipe is a set of instructions",
      "section": "Start learning",
      "summary": "Learn the few ideas you need before editing a recipe.",
      "keywords": [
        "beginner",
        "getting started",
        "overview"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "An index is a set of answers saved from Bitcoin data so you can look them up later. A recipe describes which data to read, what to calculate, and what to keep. The Recipe editor helps you write those instructions. It does not begin scanning Bitcoin when you open, edit, validate or save a recipe."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "how-it-fits",
              "label": "Next: see how the parts fit together"
            },
            {
              "id": "first-index",
              "label": "Try the first editing session"
            },
            {
              "id": "nav:reference",
              "label": "Already know the concepts? Open exact reference"
            }
          ]
        },
        {
          "type": "p",
          "text": "For example, you might want a list of transactions, the values of their outputs, or inscription reveals with a particular content type. Start with one small question. Say what one result row should contain and what uniquely identifies it. That becomes your table and its key."
        },
        {
          "type": "steps",
          "items": [
            "Read How it fits together to separate the recipe from its source data and saved results.",
            "Try Your first index: transaction IDs. You can finish the editing exercise without downloading blocks.",
            "Use the canvas to follow the source through operations to an output. Select a node to inspect it.",
            "Validate the draft. Fix one reported problem at a time, then save the definition if you want to keep it.",
            "Only consider running it after reviewing prerequisites, the source range and any state that must already exist."
          ]
        },
        {
          "type": "p",
          "text": "Help stays in the normal content viewport beside the Recipe workspace. Reading or searching Help does not replace the draft. Tutorial downloads and imports are separate, explicit actions."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "how-it-fits",
              "label": "How the parts fit together"
            },
            {
              "id": "first-index",
              "label": "A practical first editing session"
            },
            {
              "id": "tutorial-bitcoin",
              "label": "Tutorial: transaction IDs and output values"
            },
            {
              "id": "glossary",
              "label": "Glossary in ordinary language"
            }
          ]
        }
      ]
    },
    {
      "id": "how-it-fits",
      "title": "How the parts fit together",
      "section": "Start learning",
      "summary": "Follow data from a source to a saved result, without confusing editing with execution.",
      "keywords": [],
      "blocks": [
        {
          "type": "diagram",
          "nodes": [
            {
              "id": "source",
              "label": "Bitcoin source",
              "detail": "Verified blocks or an admitted dependency"
            },
            {
              "id": "recipe",
              "label": "Recipe",
              "detail": "Read fields → calculate → keep rows"
            },
            {
              "id": "review",
              "label": "Reviewed run",
              "detail": "Choose range, dependencies and storage"
            },
            {
              "id": "result",
              "label": "Saved index",
              "detail": "Rows or state with checked coverage"
            }
          ],
          "edges": [
            {
              "from": "source",
              "to": "recipe",
              "label": "supplies events"
            },
            {
              "from": "recipe",
              "to": "review",
              "label": "saved definition"
            },
            {
              "from": "review",
              "to": "result",
              "label": "explicit execution"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "first-index",
              "label": "Next: try the first editing session"
            },
            {
              "id": "nav:concepts",
              "label": "Explore the concepts in more depth"
            }
          ]
        },
        {
          "type": "p",
          "text": "The source supplies events: one transaction, an inscription reveal, an output, or another declared unit. A field is one fact on an event. An operation uses those facts. A table names the result you keep; its key identifies a row. A dependency supplies separately pinned evidence from another index."
        },
        {
          "type": "p",
          "text": "The canvas and JSON describe the same executable recipe. Moving a node changes its layout. Changing a function, field, table or connection may change the program. A supported graph must compile back to the same executable definition; unsupported structures remain available in JSON."
        },
        {
          "type": "table",
          "headers": [
            "Thing",
            "What it tells you",
            "What it does not tell you"
          ],
          "rows": [
            [
              "Validation",
              "The current compiler accepts the definition.",
              "That the recipe answers your question or has available input data."
            ],
            [
              "Saved definition",
              "You can reload these instructions and identify their revision.",
              "That any blocks have been processed."
            ],
            [
              "Coverage",
              "Which source units were evaluated for that result.",
              "That all Bitcoin history or all other indexes are present."
            ],
            [
              "Checkpoint",
              "A checked saved state at a particular point.",
              "Permission to skip a required prefix or substitute unrelated data."
            ]
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "source-choices",
              "label": "Choose the source that supplies the facts"
            },
            {
              "id": "tables",
              "label": "Tables, keys, conflicts and selected outputs"
            },
            {
              "id": "execution",
              "label": "After saving: execution is a separate decision"
            },
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            }
          ]
        }
      ]
    },
    {
      "id": "first-index",
      "title": "A practical first editing session",
      "section": "Start learning",
      "summary": "A complete beginner workflow with safe stopping points.",
      "keywords": [
        "beginner",
        "practice",
        "create",
        "import",
        "save"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Choose a practical starting point: create an output-value flow with the canvas controls, or follow the transaction-JSON import exercise below. Both finish with a checked definition and require no blockchain download."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "tutorial-canvas",
              "label": "Create a flow with the canvas controls"
            },
            {
              "id": "tutorial-bitcoin",
              "label": "Open the transaction-JSON walkthrough"
            }
          ]
        },
        {
          "type": "h2",
          "text": "Import a checked transaction recipe"
        },
        {
          "type": "steps",
          "items": [
            "Open Recipe and keep Help visible to its right. If you already have unsaved work, export it or keep the draft before importing a tutorial.",
            "Open the transaction-ID tutorial and read its expected row. Download its JSON then use File → Import JSON.",
            "Open JSON. Find gateway.recipe.name, source, tables and steps. Notice that all executable instructions live under gateway.recipe.",
            "Choose Validate draft. If an error appears, use its JSON pointer or location to find the affected value.",
            "Choose Save draft. Open Recipes, refresh the list, select the saved recipe, then load it to confirm it returns.",
            "Stop after saving. Nothing has been indexed. The execution article explains the later reviewed workflow."
          ]
        },
        {
          "type": "p",
          "text": "You do not need to understand every advanced function before this first exercise. Work out the source, the row and its key first. Use the searchable reference when a particular field or option becomes relevant."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "tutorial-bitcoin",
              "label": "Tutorial: transaction IDs and output values"
            },
            {
              "id": "menus-json",
              "label": "JSON: the complete document"
            },
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            },
            {
              "id": "execution",
              "label": "After saving: execution is a separate decision"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "tutorial-canvas",
              "label": "Try the practical canvas creation tutorial"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:walkthroughs",
              "label": "Choose a walkthrough by complexity"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-file",
      "title": "File: import, export and metadata",
      "section": "Editor controls",
      "summary": "Bring a document into the draft or take a portable copy away.",
      "keywords": [],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Action",
            "How to use it",
            "Effect"
          ],
          "rows": [
            [
              "Import JSON",
              "Choose a complete namespaced JSON file. Confirm replacement only if you want to discard current changes.",
              "Loads a draft; does not save or run it."
            ],
            [
              "Export JSON",
              "Download the current complete document.",
              "Keeps unrelated visible JSON namespaces; does not include CBOR-only opaque data."
            ],
            [
              "New draft",
              "Start the default reveal recipe after the replacement check.",
              "Clears the previous definition and attached metadata template."
            ],
            [
              "Other recipe starters",
              "Choose state tables, reveal tables, header, Raw block or Raw body projection.",
              "Creates a starting definition with the selected contract; it still needs review and validation."
            ],
            [
              "Import inscription metadata",
              "Choose a CBOR file and inspect its recognized recipe and other metadata.",
              "Can attach a template; a recognized recipe replaces the draft only through its guarded flow."
            ],
            [
              "Preview fields",
              "Encode a current metadata preview and inspect its field tree.",
              "Does not publish an inscription."
            ],
            [
              "Export metadata CBOR",
              "Download the actual namespaced CBOR tree.",
              "Keeps supported imported opaque entries under the template rules."
            ],
            [
              "Clear metadata template",
              "Detach imported opaque metadata deliberately.",
              "Keeps the recipe draft; later export no longer uses that template."
            ]
          ]
        },
        {
          "type": "p",
          "text": "JSON and CBOR are two representations of the document tree. Exact JSON spelling survives JSON save/load. CBOR import can normalize whitespace, ordering and numeric spelling, so review and validate the resulting draft."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "metadata",
              "label": "Recipe JSON and inscription metadata"
            },
            {
              "id": "metadata-inspector",
              "label": "Inspect every CBOR field"
            },
            {
              "id": "menus-json",
              "label": "JSON: the complete document"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "starter-state",
              "label": "State starter"
            },
            {
              "id": "starter-reveals",
              "label": "Reveal starter"
            },
            {
              "id": "starter-headers",
              "label": "Header starter"
            },
            {
              "id": "starter-blocks",
              "label": "Block starter"
            },
            {
              "id": "starter-bodies",
              "label": "Body starter"
            },
            {
              "id": "menus-wizard",
              "label": "Build a custom recipe with the Wizard"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-edit",
      "title": "Edit: identity, nodes and details",
      "section": "Editor controls",
      "summary": "Set what a recipe means and edit the selected node.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "Edit contains the recipe ID, display name and origin, plus controls appropriate to the current canvas. An ID is a stable local name; the display name is for people. Origin is the first permitted source block. It is not a command to start scanning, and stateful contracts may require zero."
        },
        {
          "type": "table",
          "headers": [
            "Control",
            "Meaning"
          ],
          "rows": [
            [
              "Add node / Add primitive",
              "Adds one operation, value, table or binding to the canvas. Configure and connect it before validation."
            ],
            [
              "Remove node / Remove selected",
              "Removes the selected node and its attached graph connections. A program source is protected where the editor requires exactly one."
            ],
            [
              "Disconnect input",
              "Removes a simple node's incoming connection. It may leave an incomplete draft."
            ],
            [
              "Selected node details",
              "Shows only settings and input choices relevant to that node kind. Field and function types must match."
            ],
            [
              "Table enabled / retained output",
              "Selects whether an output is part of the executable definition. Disabling state that is still read or written is invalid."
            ],
            [
              "Open body / Open else",
              "Drills into an operation's nested control branch. It does not execute that branch."
            ]
          ]
        },
        {
          "type": "p",
          "text": "A partially connected graph is allowed while you edit, but Validate and Save require a complete executable definition. Read the draft-status message when graph changes cannot yet produce valid JSON."
        },
        {
          "type": "p",
          "text": "Edit → Compose after output imports a compatible typed consumer and inlines it after a producer's explicit row output. It is an authoring transformation, not a separately scheduled dependency. It requires the supported one-row-output shape and compatible field names. Review the resulting JSON and validate it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nodes",
              "label": "Node kinds: what each card represents"
            },
            {
              "id": "ports-wires",
              "label": "Ports and wires: order, values and declarations"
            },
            {
              "id": "variables",
              "label": "Variables and scope: names are not magic fields"
            },
            {
              "id": "tables",
              "label": "Tables, keys, conflicts and selected outputs"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-recipes",
      "title": "Recipes: saved definitions",
      "section": "Editor controls",
      "summary": "Select and reload a saved definition without silently replacing current work.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "Refresh list reads the local recipe registry. Selecting an item only selects it; Load selected draft performs the explicit load. If the draft has unsaved changes, the replacement decision lets you cancel and keep editing."
        },
        {
          "type": "p",
          "text": "A saved recipe has an exact revision and semantic fingerprint. Changing it can invalidate downstream bindings to its old revision. A saved recipe is separate from a configured index track and separate again from a run."
        },
        {
          "type": "p",
          "text": "Loading another definition clears the previous attached metadata template. To retain CBOR-only metadata from an imported file, export or keep that template before switching."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            },
            {
              "id": "dependencies",
              "label": "Dependencies, lookups and exports"
            },
            {
              "id": "metadata",
              "label": "Recipe JSON and inscription metadata"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-flow",
      "title": "Flow: choose a view or a starting point",
      "section": "Editor controls",
      "summary": "Choose a simple projection, a full program, or portable AI guidance.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "The simple flow is useful for selecting transaction or output fields and retaining rows. The program view exposes the instruction tree, expressions, declarations and bindings. Available starters create real executable definitions; they are not evidence of processed data."
        },
        {
          "type": "p",
          "text": "Use the mode and starter controls shown for your current recipe. A mode can only represent supported structures. The editor keeps JSON available when it cannot safely represent a document. Undo in the current flow restores a recorded graph editing state; it is not a database rollback or an undo for completed index execution."
        },
        {
          "type": "p",
          "text": "Build with AI prepares a portable specification for another assistant. Build an index asks for JSON; Learn the editor asks for conversation. Gateway itself makes no AI connection. Returned JSON is staged, validated and explicitly adopted before saving."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "canvas",
              "label": "Read and move around the canvas"
            },
            {
              "id": "build-with-ai",
              "label": "Build with AI: portable help, local validation"
            },
            {
              "id": "tutorial-bitcoin",
              "label": "Tutorial: transaction IDs and output values"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-find",
      "title": "Find: navigate nodes and individual connections",
      "section": "Editor controls",
      "summary": "Reach crowded or distant parts of a graph without guessing which line you clicked.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "Find flow node selects an exact node from its label and ID. Program returns to the current program overview. When you open a branch, the visible graph focuses on that scope; choosing another node can reveal its expression or context."
        },
        {
          "type": "p",
          "text": "Find connection lists each source/output → target/input relationship separately. Use it when several routes are close together. Selecting a wire shows its endpoints and type; it does not disconnect the wire. Disconnect selected connection is a separate explicit edit."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "ports-wires",
              "label": "Ports and wires: order, values and declarations"
            },
            {
              "id": "canvas",
              "label": "Read and move around the canvas"
            },
            {
              "id": "dependencies",
              "label": "Dependencies, lookups and exports"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-json",
      "title": "JSON: the complete document",
      "section": "Editor controls",
      "summary": "Inspect exact namespaced source and its saved fingerprints.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "JSON displays the complete document, including unrelated namespaces. The executable subtree is gateway.recipe. Use this view for structures the canvas cannot safely represent, precise comparisons and compiler locations. JSON does not allow comments, trailing commas or duplicate object keys."
        },
        {
          "type": "code",
          "text": "{\"gateway\":{\"recipe\":{\"version\":1,\"id\":\"my-index\",\"name\":\"My index\",\"source\":\"bitcoin.transaction\",\"origin\":0,\"history\":\"sparse\",\"dependencies\":[],\"tables\":[{\"name\":\"items\",\"key\":\"txid\"}],\"steps\":[{\"op\":\"write\",\"table\":\"items\",\"row\":{\"txid\":{\"field\":[\"txid\"]}}}]}}}"
        },
        {
          "type": "p",
          "text": "Recipe fingerprints describe a saved or validated snapshot. Semantic fingerprint identifies executable semantics and interpreter rules. Exact JSON SHA-256 identifies the UTF-8 bytes. Revision binds the semantic identity and exact document. Editing your draft does not change an already displayed saved snapshot."
        },
        {
          "type": "p",
          "text": "Download exact JSON preserves the snapshot whose identity is shown. Ordinary JSON export uses the current draft. Neither downloads a CBOR template's opaque entries."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "standard",
              "label": "The current recipe document standard"
            },
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            },
            {
              "id": "metadata",
              "label": "Recipe JSON and inscription metadata"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-help",
      "title": "Help: learn beside the canvas",
      "section": "Editor controls",
      "summary": "Keep the editor and its reference visible at the same time.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "Help opens in the normal content viewport to the right of the workspace. It is isolated from the canvas application. Searching, following an article or viewing a reference entry does not reload the Recipe editor or replace its unsaved text."
        },
        {
          "type": "p",
          "text": "Recipe opens on the guide home. Start with the beginner path or your first index. Use the search field in the Help header to find a source, function, field, operation or error term. Installed reference entries show their actual types and availability; the presence of a signature does not imply every source/storage combination permits it."
        },
        {
          "type": "p",
          "text": "Open Guide contents to explore the learning and reference paths. Each title is a link to its topic; the separate arrow expands or collapses its children without changing the page. The contents scroll with the article. The pinned bottom breadcrumb shows the page’s actual parents and scrolls sideways when its path is long. Search in narrows results to a path. Content section narrows them to a labelled section, such as Metadata or Source fields. Keep All sections to search across those groups."
        },
        {
          "type": "p",
          "text": "The pinned Help header has Back, Home, Forward and Up to the left of search. Back and Forward revisit pages or searches you visited; Up opens the topic’s parent even if you have never visited it. Home opens the guide home. The shared tools bar provides Maximise, Restore and Close for every tools page. Close returns the available space to the canvas; the expand control reopens the same tools page. Your draft, search and reading position stay in place when you visit another main tab."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "start-here",
              "label": "Start here: a recipe is a set of instructions"
            },
            {
              "id": "troubleshooting",
              "label": "When something does not work"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-wizard",
              "label": "Wizard: build one decision at a time"
            },
            {
              "id": "menus-output",
              "label": "Output: inspect and test a small input"
            }
          ]
        }
      ]
    },
    {
      "id": "canvas",
      "title": "Read and move around the canvas",
      "section": "Canvas",
      "summary": "Use layout as a way to understand the recipe, without confusing layout with execution.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "Read a simple flow from source through field selection to retained output. Read a program using execution arrows first; then inspect the value inputs feeding each operation. Declaration connections register tables and bindings with the source. A line crossing another line is not a join unless there is an actual port."
        },
        {
          "type": "steps",
          "items": [
            "Select a node to open its settings. A visible category label helps identify its role.",
            "Use Find to select a node or exact connection when the graph is crowded.",
            "Drag empty canvas to pan. Use the zoom controls, reset and Fit to see the relevant graph.",
            "Drag nodes in any direction, including left or above the starting origin. Coordinates may be negative.",
            "With a node heading focused, arrow keys move it 10 pixels; Shift plus an arrow moves it 40. Canvas arrow keys pan instead.",
            "Use Escape to leave a tool panel. Touch cancellation rolls back an unfinished node move."
          ]
        },
        {
          "type": "p",
          "text": "Fit includes visible wire extents. Widely separated nodes can require a very small zoom. The ±10,000,000 whole-pixel coordinate bound protects browser and serialization precision; it is not a visible wall at the original origin. Moving, panning and zooming do not change the executable result."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nodes",
              "label": "Node kinds: what each card represents"
            },
            {
              "id": "ports-wires",
              "label": "Ports and wires: order, values and declarations"
            },
            {
              "id": "menus-find",
              "label": "Find: navigate nodes and individual connections"
            }
          ]
        }
      ]
    },
    {
      "id": "nodes",
      "title": "Node kinds: what each card represents",
      "section": "Canvas",
      "summary": "Every current simple and program node kind has a distinct job.",
      "keywords": [],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Kind",
            "Role and use"
          ],
          "rows": [
            [
              "source",
              "Chooses the input source, storage contract and optional execution profile. One program source owns the entry and declaration inputs."
            ],
            [
              "outputs",
              "Simple flow: keeps output events from ordered Bitcoin transaction events."
            ],
            [
              "project",
              "Simple flow: chooses the available fields carried forward."
            ],
            [
              "retain",
              "Simple flow: names a saved output table/key and whether it is included."
            ],
            [
              "step",
              "Program: executes an operation such as let, if, read, put or emit in control order."
            ],
            [
              "field",
              "Reads a current source event field. Availability depends on source, event kind and contract."
            ],
            [
              "literal",
              "Supplies a fixed value. Typed programs require a kind-specific value representation."
            ],
            [
              "variable",
              "Reads a name already bound by a prior operation in the valid scope."
            ],
            [
              "call",
              "Calls a declared function with its inputs in argument order."
            ],
            [
              "object",
              "Combines named input values into an object; scalar writes use this for a row."
            ],
            [
              "table",
              "Declares a named table, key and conflict rule; its use depends on the storage contract."
            ],
            [
              "sink",
              "Declares a native output accepted by a specific contract, such as a Sat identity sink. It is not an arbitrary table."
            ],
            [
              "dependency",
              "Pins an existing parent export/checkpoint with exact identity and coverage contract."
            ],
            [
              "lookup",
              "Pins an installed source-point lookup provider; it is read-only."
            ],
            [
              "export",
              "Declares an output available to a dependent recipe under its supported contract."
            ]
          ]
        },
        {
          "type": "p",
          "text": "Colour accents group roles as Source, Operation, Value, Table, Output and Binding, while printed labels name the exact node kind. Colour never determines compatibility. The node's kind, named ports and selected contract do."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "ports-wires",
              "label": "Ports and wires: order, values and declarations"
            },
            {
              "id": "operations",
              "label": "Operations: what executes and when"
            },
            {
              "id": "expressions",
              "label": "Values, expressions and types"
            },
            {
              "id": "dependencies",
              "label": "Dependencies, lookups and exports"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:reference-nodes",
              "label": "Look up an exact node kind"
            }
          ]
        }
      ]
    },
    {
      "id": "ports-wires",
      "title": "Ports and wires: order, values and declarations",
      "section": "Canvas",
      "summary": "Trace a connection by its named endpoints and relationship.",
      "keywords": [],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Relationship",
            "Appearance",
            "Meaning"
          ],
          "rows": [
            [
              "Execution",
              "Solid line; triangle port",
              "entry starts a program; next continues it; body and else enter nested scopes; in receives control."
            ],
            [
              "Value",
              "Solid line; circle port",
              "value feeds expr, key, arg:N or member:name. A value does not itself schedule an operation."
            ],
            [
              "Declaration",
              "Dashed line; square port",
              "declare registers a table, sink, dependency, lookup or export at the source's matching named input."
            ],
            [
              "Table reference",
              "Dotted line; double-square port",
              "table tells a read/write operation which declared table or binding it addresses."
            ]
          ]
        },
        {
          "type": "p",
          "text": "All routes use a deliberate rounded orthogonal treatment. Shared routes receive separated lanes where possible. A wire can be selected with a click or keyboard Enter/Space; a thicker stroke, subtle shadow and endpoint details identify the exact connection. Find connection offers a separate selectable entry even when geometry is crowded."
        },
        {
          "type": "p",
          "text": "A program input accepts one connection. Function arguments use zero-based ports arg:0, arg:1 and so on; object ports use member:name. Control outputs have one successor. Value outputs may feed multiple consumers. Cycles are rejected: persistent state uses explicit read/put/delete operations rather than a wire loop."
        },
        {
          "type": "p",
          "text": "Disconnect is explicit. Selecting a connection alone keeps it intact. An invalid or missing connection may leave the draft incomplete until you repair it and validate."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-find",
              "label": "Find: navigate nodes and individual connections"
            },
            {
              "id": "operations",
              "label": "Operations: what executes and when"
            },
            {
              "id": "variables",
              "label": "Variables and scope: names are not magic fields"
            }
          ]
        },
        {
          "type": "p",
          "text": "Escape clears a selected connection. Flow → Undo restores a recorded disconnect. Shared physical pins and extreme zoom can still overlap; Find connection remains the precise way to choose each connection."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:reference-ports",
              "label": "Look up named ports"
            },
            {
              "id": "syntax:flow_edge",
              "label": "Serialized connection fields"
            }
          ]
        }
      ]
    },
    {
      "id": "standard",
      "title": "The current recipe document standard",
      "section": "Reference concepts",
      "summary": "Executable fields live directly below gateway.recipe.",
      "keywords": [
        "namespace",
        "JSON",
        "gateway.recipe",
        "document",
        "schema"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Use a JSON object containing gateway, whose recipe member is an object with integer version 1. Names are case-sensitive. There is no public format field and no nested definition wrapper. Other root namespaces can coexist, but they do not gain Gateway execution authority."
        },
        {
          "type": "table",
          "headers": [
            "Group",
            "Meaning"
          ],
          "rows": [
            [
              "version, id, name",
              "Standard version and local presentation identity. IDs use lowercase letters, digits, underscore and hyphen, start with a letter/digit, and are at most 64 characters."
            ],
            [
              "source, origin, history",
              "Which events are read, their lower block bound and how coverage is evaluated."
            ],
            [
              "storage, execution_profile",
              "Optional declared typed storage and execution behavior. Omit for ordinary scalar sparse recipes."
            ],
            [
              "tables, dependencies, lookups, exports",
              "Names and contracts for retained rows, parent evidence, point lookups and exposed outputs."
            ],
            [
              "steps or ordered.steps",
              "Scalar instructions or the typed event program. These forms are not interchangeable."
            ],
            [
              "flow",
              "Optional graph representation bound to the same executable recipe. Flow versions describe graph structure, not metadata transport."
            ]
          ]
        },
        {
          "type": "p",
          "text": "The field reference is generated from the installed structs and parser rules. It lists allowed fields, not all valid combinations. Unknown structural fields, duplicate keys, unsupported versions and ambiguous names are rejected. The current compiler decides whether the combination is valid."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "expressions",
              "label": "Values, expressions and types"
            },
            {
              "id": "metadata",
              "label": "Recipe JSON and inscription metadata"
            },
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "syntax:gateway.recipe",
              "label": "Exact recipe fields"
            },
            {
              "id": "nav:syntax-document",
              "label": "Recipe and table grammar"
            }
          ]
        }
      ]
    },
    {
      "id": "source-choices",
      "title": "Choose the source that supplies the facts",
      "section": "Reference concepts",
      "summary": "Start with the smallest source that actually exposes your required information.",
      "keywords": [
        "source",
        "event",
        "field",
        "contract",
        "data"
      ],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Source",
            "Use it for",
            "Important boundary"
          ],
          "rows": [
            [
              "bitcoin.transaction",
              "Scalar rows from transaction identity, height and location.",
              "No arbitrary input/output fields."
            ],
            [
              "bitcoin.reveal",
              "Inscription reveal facts and optional metadata/properties.",
              "Reveal evidence is not current ownership; scalar sparse and typed ordered table contracts differ."
            ],
            [
              "bitcoin.ordered",
              "Typed transaction/input/output event programs.",
              "Event fields exist only on the appropriate event kind."
            ],
            [
              "bitcoin.events",
              "Generic verified Bitcoin event programs and protocol construction.",
              "No hidden protocol result is implied by selecting the source."
            ],
            [
              "bitcoin.header",
              "Header projections.",
              "Headers do not contain transaction bodies."
            ],
            [
              "bitcoin.block",
              "Verified whole-block projections.",
              "A decoded block does not imply a saved historical index."
            ],
            [
              "bitcoin.block_body",
              "Raw block-body projections.",
              "Raw bytes and derived facts are different retained products."
            ],
            [
              "dependency.utxo",
              "Projection from a pinned UTXO dependency.",
              "Requires the exact supported snapshot/delta and address storage contract."
            ],
            [
              "bitcoin.fifo",
              "Sat FIFO state.",
              "Continuous genesis prefix and fixed Sat table contracts are required."
            ]
          ]
        },
        {
          "type": "p",
          "text": "The live reference lists each source's fields, events, function signatures and state variants. Read the selected source AND storage/history variant; do not combine every advertised feature as though it formed one universal language."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "storage",
              "label": "Storage contracts: rows, state and snapshots"
            },
            {
              "id": "profiles",
              "label": "Execution profiles and source profiles"
            },
            {
              "id": "dependencies",
              "label": "Dependencies, lookups and exports"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:reference-sources",
              "label": "Browse sources, contracts and fields"
            }
          ]
        }
      ]
    },
    {
      "id": "storage",
      "title": "Storage contracts: rows, state and snapshots",
      "section": "Reference concepts",
      "summary": "Choose how results persist before building stateful logic.",
      "keywords": [
        "state",
        "snapshot",
        "persistent",
        "rows",
        "sparse",
        "ordered"
      ],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Contract",
            "Meaning",
            "Restriction"
          ],
          "rows": [
            [
              "No storage field",
              "Scalar sparse rows.",
              "bitcoin.transaction or bitcoin.reveal scalar steps."
            ],
            [
              "rows.json.v1",
              "Independent typed rows emitted per source block.",
              "Uses emit; not arbitrary persistent table state."
            ],
            [
              "tables.cow.v1",
              "Custom persistent typed tables with copy-on-write state.",
              "Ordered continuous prefix; use read/put/delete. No independent emit rows or outgoing exports."
            ],
            [
              "bitcoin.utxo.cow.v2",
              "Native-shaped UTXO state.",
              "Genesis prefix and fixed coins/outpoint plus counts/txid shapes."
            ],
            [
              "bitcoin.address.cow.v1",
              "Supported address projection state.",
              "Pinned dependency.utxo snapshot/delta contract."
            ],
            [
              "bitcoin.sats.cow.v1",
              "Sat FIFO outputs and optional history.",
              "Genesis prefix; outputs/outpoint and optional history/output, plus specific native sinks."
            ]
          ]
        },
        {
          "type": "p",
          "text": "A table label does not select a protocol. Calling a table inscriptions or sats cannot provide missing source fields or storage behavior. Storage is a compiler-checked contract and execution is admitted separately against actual available evidence."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "tables",
              "label": "Tables, keys, conflicts and selected outputs"
            },
            {
              "id": "execution",
              "label": "After saving: execution is a separate decision"
            },
            {
              "id": "tutorial-sats",
              "label": "Tutorial: understand the real Sat FIFO program"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:reference-sources",
              "label": "Inspect each source’s storage contracts"
            }
          ]
        }
      ]
    },
    {
      "id": "profiles",
      "title": "Execution profiles and source profiles",
      "section": "Reference concepts",
      "summary": "Know which profile you can choose and which merely describes the host.",
      "keywords": [
        "streaming",
        "execution_profile",
        "source profile",
        "builders"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "The editable execution_profile is normally omitted. The explicit gateway-ordered-streaming-v2 profile enables the declared collection builders and script-token iteration. Choose it only when those operations are needed. It increases defined accounting limits, not physical memory or unlimited work."
        },
        {
          "type": "p",
          "text": "A source profile in the catalogue describes the host's event/contract implementation. It is not a free-form public recipe setting. Internal experimental profile names are not substitutes for admitted public execution. Do not copy an internal constant into execution_profile."
        },
        {
          "type": "p",
          "text": "Streaming builders are temporary mutable collections. Freeze a builder before publishing a normal value. Builders cannot cross forbidden event/source boundaries. A resource-limit error stops the source unit rather than silently returning a truncated result."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "operations",
              "label": "Operations: what executes and when"
            },
            {
              "id": "limits",
              "label": "Limits: finite work and honest failure"
            },
            {
              "id": "variables",
              "label": "Variables and scope: names are not magic fields"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "property:gateway.recipe.execution_profile",
              "label": "Public execution profile field"
            },
            {
              "id": "limit:streaming_profile",
              "label": "Installed streaming profile"
            },
            {
              "id": "nav:reference-functions",
              "label": "Functions and admitted signatures"
            }
          ]
        }
      ]
    },
    {
      "id": "tables",
      "title": "Tables, keys, conflicts and selected outputs",
      "section": "Reference concepts",
      "summary": "Decide what one stored row means and how it is identified.",
      "keywords": [
        "row",
        "key",
        "conflict",
        "output",
        "retained",
        "enabled"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "A table is a named result or state collection. A key identifies one entry. In scalar rows, the declared key column must be present as nonempty text in every emitted row. Typed operations pass a key expression separately and must satisfy their selected table/storage contract."
        },
        {
          "type": "table",
          "headers": [
            "Choice",
            "Meaning"
          ],
          "rows": [
            [
              "name",
              "Unique declared table name. Refer to exactly this name from operations."
            ],
            [
              "key",
              "Key column/contract label, such as txid, ref, outpoint or output. The compiler validates fixed native shapes."
            ],
            [
              "on_conflict omitted or empty",
              "Reject conflicting duplicate rows under the relevant row contract."
            ],
            [
              "on_conflict identical",
              "Permit exactly identical repeated rows where supported; this is not overwrite or merge."
            ],
            [
              "enabled in a flow node",
              "Include this output declaration in the saved executable graph. It is a graph option, not a public table field."
            ],
            [
              "history",
              "Optional retained historical output ranges only in the supported Sat table contract; it is not a generic time machine."
            ]
          ]
        },
        {
          "type": "p",
          "text": "Read obtains an existing value, put inserts/replaces state under its contract, and delete removes state. Emit/write produce output rows. These operations are not available in every storage mode. A disabled output has no implied coverage."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "operations",
              "label": "Operations: what executes and when"
            },
            {
              "id": "storage",
              "label": "Storage contracts: rows, state and snapshots"
            },
            {
              "id": "dependencies",
              "label": "Dependencies, lookups and exports"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "syntax:table",
              "label": "Exact table fields"
            },
            {
              "id": "catalogue:table_conflicts",
              "label": "Current conflict policies"
            }
          ]
        }
      ]
    },
    {
      "id": "expressions",
      "title": "Values, expressions and types",
      "section": "Reference concepts",
      "summary": "Build a value from a field, literal, variable or function.",
      "keywords": [
        "type",
        "types",
        "uint",
        "unsigned integer",
        "bool",
        "bytes",
        "text",
        "literal",
        "missing",
        "invalid",
        "null",
        "scalar",
        "typed"
      ],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Form",
            "Scalar sparse",
            "Typed program"
          ],
          "rows": [
            [
              "Source field",
              "{\"field\":[\"height\"]}",
              "{\"field\":\"height\"}"
            ],
            [
              "Variable",
              "{\"variable\":\"label\"}",
              "{\"var\":\"label\"}"
            ],
            [
              "Literal",
              "{\"literal\":\"hello\"}",
              "{\"literal\":{\"kind\":\"text\",\"text\":\"hello\"}}"
            ],
            [
              "Call",
              "{\"call\":\"eq\",\"args\":[...]}",
              "{\"call\":\"eq\",\"args\":[...]}"
            ],
            [
              "Object",
              "Row maps contain scalar expressions.",
              "object maps member names to expressions."
            ]
          ]
        },
        {
          "type": "p",
          "text": "Typed uint values are canonical decimal strings, for example {kind:uint,uint:123} with both the keys and the value written as JSON strings: {\"kind\":\"uint\",\"uint\":\"123\"}. Typed bytes use base64 text. Ranges are arrays of inclusive start and exclusive end decimal strings. Lists and objects contain typed values. Do not substitute JSON numbers for uint strings."
        },
        {
          "type": "p",
          "text": "Missing, invalid and null are different. Scalar present checks whether a value exists; valid checks whether it is acceptable. Typed missing is its own kind, not scalar null. An optional field may be absent on an event. Guard the event kind and presence before using it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "variables",
              "label": "Variables and scope: names are not magic fields"
            },
            {
              "id": "operations",
              "label": "Operations: what executes and when"
            },
            {
              "id": "limits",
              "label": "Limits: finite work and honest failure"
            }
          ]
        },
        {
          "type": "p",
          "text": "Typed literal JSON uses decimal strings for uint. When a typed sparse row is exported, the output adapter writes exact JSON numeric tokens for uint members. Do not confuse the program value encoding with the result-row encoding, or parse large output integers through an imprecise floating-point path."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "structured-results",
              "label": "Structured results and every fixed member"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:reference-functions",
              "label": "Find a function by purpose"
            },
            {
              "id": "nav:syntax-scalar",
              "label": "Scalar expression grammar"
            },
            {
              "id": "nav:syntax-typed",
              "label": "Typed values and expression grammar"
            }
          ]
        }
      ]
    },
    {
      "id": "operations",
      "title": "Operations: what executes and when",
      "section": "Reference concepts",
      "summary": "Follow the control path one instruction at a time.",
      "keywords": [
        "steps",
        "instructions",
        "control",
        "body",
        "else"
      ],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Operation",
            "Purpose"
          ],
          "rows": [
            [
              "let",
              "Evaluate an expression and bind its value to a name."
            ],
            [
              "require",
              "Scalar: skip the current event if false. Typed: fail the source unit if false. It is not interchangeable with if."
            ],
            [
              "write",
              "Scalar: emit a named row map into a declared output table."
            ],
            [
              "for_events",
              "Typed: the single outer loop receiving source events. Put event instructions inside its body."
            ],
            [
              "for_range",
              "Repeat a bounded number of times, binding a uint loop variable."
            ],
            [
              "for_each",
              "Visit a list and bind an object with index and value."
            ],
            [
              "if",
              "Choose body or else using a boolean expression."
            ],
            [
              "read",
              "Read a declared state table or admitted read-only binding into a variable."
            ],
            [
              "put / delete",
              "Update or remove persistent state in the selected contract."
            ],
            [
              "emit",
              "Emit typed output to a declared row table or permitted native sink."
            ],
            [
              "builder_begin / builder_add",
              "Create and accumulate a temporary list, bytes or groups builder in streaming mode."
            ],
            [
              "builder_freeze / builder_drop",
              "Freeze a builder into a normal immutable value, or discard it."
            ],
            [
              "for_script_tokens",
              "Streaming token iteration over bytes, with explicit malformed/end behavior."
            ]
          ]
        },
        {
          "type": "p",
          "text": "Typed programs require exactly one outer for_events instruction. Instructions beside that loop are rejected. Nested loops, scope depth, sequential instruction counts and work are all bounded. Read each operation's exact fields in the generated reference."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "variables",
              "label": "Variables and scope: names are not magic fields"
            },
            {
              "id": "profiles",
              "label": "Execution profiles and source profiles"
            },
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "structured-results",
              "label": "Structured results and every fixed member"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:reference-operations",
              "label": "Every instruction and loop binding"
            },
            {
              "id": "syntax:scalar_step",
              "label": "Scalar step fields"
            },
            {
              "id": "syntax:ordered_instruction",
              "label": "Typed instruction shape"
            }
          ]
        }
      ]
    },
    {
      "id": "variables",
      "title": "Variables and scope: names are not magic fields",
      "section": "Reference concepts",
      "summary": "Distinguish a source field, a temporary name and persistent state.",
      "keywords": [
        "binding",
        "scope",
        "temporary",
        "state",
        "loop"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "A field comes from the current event. A variable is a name your program binds. A table stores state across source units according to its contract. Giving a variable the same name as a table or a source field does not connect them."
        },
        {
          "type": "steps",
          "items": [
            "Bind a variable with let or a supported operation such as read before referencing it.",
            "Use scalar variable or typed var according to the expression language.",
            "Keep the binding in an available scope and ensure it exists on every control path where you read it.",
            "For for_range, use the declared loop name as the current index. For for_each, read the loop object's index and value members.",
            "Use builder name to refer to a live builder and as for its declared result. builder_add may bind the prior length; builder_freeze requires its result name.",
            "Store persistent knowledge explicitly with put and recover it with read. A temporary variable is not a checkpoint."
          ]
        },
        {
          "type": "p",
          "text": "Tutorial variable names describe that tutorial only. In the Sat recipe, coinbase_stream accumulates the subsidy and fees assigned to coinbase, stream holds the current transaction's FIFO ranges, and split holds a range_split result. Trace the actual let/read expressions before using any name. The compiler and source contract determine lifetime; declarations in one branch do not make arbitrary names globally available."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "expressions",
              "label": "Values, expressions and types"
            },
            {
              "id": "operations",
              "label": "Operations: what executes and when"
            },
            {
              "id": "tutorial-sats",
              "label": "Tutorial: understand the real Sat FIFO program"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "structured-results",
              "label": "Structured results and every fixed member"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "result:for_each",
              "label": "List loop binding members"
            },
            {
              "id": "result:for_script_tokens",
              "label": "Script loop binding members"
            },
            {
              "id": "operation:builder_freeze",
              "label": "Freezing a builder"
            }
          ]
        }
      ]
    },
    {
      "id": "dependencies",
      "title": "Dependencies, lookups and exports",
      "section": "Reference concepts",
      "summary": "Use existing evidence without silently trusting unrelated results.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "A dependency names another saved or built-in result and pins its instance, revision, semantic hash, export, coverage and type. The alias is local to this recipe. The pinned identity makes the requested evidence precise. A new parent revision requires an intentional update; it is not automatically interchangeable."
        },
        {
          "type": "p",
          "text": "same_block means the child expects matching evidence for the same evaluated block. Snapshot and snapshot/delta contracts instead require the supported checked state at their point. Coverage distinguishes an unavailable parent from a valid parent with no matching key. Missing data must not be replaced by invented zeroes."
        },
        {
          "type": "p",
          "text": "Lookups identify installed source-point providers. Their source, provider, revision, hash, key and type are a binding; choose an advertised binding and keep its contract intact. They are read-only. Exports expose supported named columns/tables to consumers; they do not schedule the parent or publish it to peers."
        },
        {
          "type": "p",
          "text": "A reviewed run can use matching saved parent coverage or an explicitly included parent track. A saved-only parent is not started automatically. Dependency readiness, local data availability and execution permission remain separate from recipe compilation."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "storage",
              "label": "Storage contracts: rows, state and snapshots"
            },
            {
              "id": "execution",
              "label": "After saving: execution is a separate decision"
            },
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:syntax-bindings",
              "label": "Dependency, lookup and export fields"
            },
            {
              "id": "nav:reference-bindings",
              "label": "Installed bindings and capabilities"
            }
          ]
        }
      ]
    },
    {
      "id": "validation",
      "title": "Validate, save and diagnose errors",
      "section": "Reference concepts",
      "summary": "Use the real compiler as a check, not as a claim that the goal is solved.",
      "keywords": [
        "compiler",
        "errors",
        "diagnostic",
        "valid",
        "save",
        "definition"
      ],
      "blocks": [
        {
          "type": "steps",
          "items": [
            "Validate the exact current draft. If the graph is incomplete, repair its missing ports or invalid settings first.",
            "Read the first diagnostic. A JSON pointer such as /steps/0/row/id identifies the affected location; byte offsets remain byte offsets.",
            "Check the source and storage contract before changing a type. A function visible elsewhere may be unavailable here.",
            "Correct the draft and validate again. Editing a staged AI response invalidates its previous success.",
            "Save only when you want a registry revision. Reopen it from Recipes to inspect its saved identity."
          ]
        },
        {
          "type": "p",
          "text": "Validation can reject unknown fields/functions, wrong argument types, duplicate keys, nonboolean tests, missing variables, invalid native table shapes, unsupported source contracts, excessive size or work, and graph/AST drift. It does not fetch blocks, verify your intended meaning or guarantee a future run can obtain its dependencies."
        },
        {
          "type": "p",
          "text": "If a save conflicts with a newer revision, preserve your current JSON and review the saved definition. Do not assume a conflict means your draft was saved. The status and saved fingerprints describe the actual outcome."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-json",
              "label": "JSON: the complete document"
            },
            {
              "id": "troubleshooting",
              "label": "When something does not work"
            },
            {
              "id": "limits",
              "label": "Limits: finite work and honest failure"
            }
          ]
        }
      ]
    },
    {
      "id": "execution",
      "title": "After saving: execution is a separate decision",
      "section": "Reference concepts",
      "summary": "Understand the later workflow without accidentally starting it.",
      "keywords": [
        "run",
        "track",
        "progress",
        "coverage",
        "history",
        "checkpoint",
        "prerequisites"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "A tutorial ends at a validated or saved definition. To use it later, Tracks → New index → Use saved recipe creates a separately configured track. Review its origin, finite range, dependencies, retained outputs and resource implications. Starting a reviewed run is an explicit action outside Help."
        },
        {
          "type": "p",
          "text": "Sparse recipes evaluate independent complete source units; an interval can contain uncovered gaps. Stateful recipes need an unbroken admitted prefix. FIFO Sat and native UTXO state start from genesis unless a matching saved prefix is legitimately available. A start-height box does not manufacture earlier state."
        },
        {
          "type": "p",
          "text": "Run progress and saved coverage answer different questions. A completed two-block run can be 100% while total saved coverage is less than 0.1%. Empty output can mean a covered block had no matches; missing coverage cannot be called an empty answer."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "how-it-fits",
              "label": "How the parts fit together"
            },
            {
              "id": "storage",
              "label": "Storage contracts: rows, state and snapshots"
            },
            {
              "id": "dependencies",
              "label": "Dependencies, lookups and exports"
            },
            {
              "id": "tutorial-sats",
              "label": "Tutorial: understand the real Sat FIFO program"
            }
          ]
        }
      ]
    },
    {
      "id": "metadata",
      "title": "Recipe JSON and inscription metadata",
      "section": "Metadata",
      "summary": "One document tree, with different preservation guarantees.",
      "keywords": [
        "CBOR",
        "inscription",
        "namespace",
        "opaque",
        "preserve",
        "encode",
        "decode"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Inscription metadata is a CBOR map. The executable recipe fields live directly at gateway.recipe, just as in JSON. There is no embedded second JSON string, codec selector, definition wrapper or hash sidecar inside the document. Hashes returned by the API are response metadata."
        },
        {
          "type": "table",
          "headers": [
            "JSON input",
            "CBOR representation"
          ],
          "rows": [
            [
              "Object / array",
              "Text-keyed map / array."
            ],
            [
              "String / boolean / null",
              "Text / boolean / null."
            ],
            [
              "Integer token",
              "Native integer where representable; otherwise bignum tag 2 or 3."
            ],
            [
              "Decimal or exponent token",
              "Exact decimal-fraction tag 4 [exponent,mantissa], without binary floating-point rounding."
            ]
          ]
        },
        {
          "type": "p",
          "text": "CBOR import normalizes JSON text. It cannot preserve the original whitespace, key order or numeric spelling. For example 1.00 and 1e0 encode as normalized decimal tag 4, while integer 1 is an integer. Revalidate and save the resulting revision; value preservation is different from exact JSON-byte identity."
        },
        {
          "type": "p",
          "text": "Outside the executable recipe, CBOR can carry byte strings, tags, floats, non-text keys, duplicate unknown keys and other values JSON cannot represent. Such entries remain opaque in the attached metadata template and are listed as opaque paths. JSON downloads omit them; CBOR export can preserve them. CBOR-only executable values inside gateway.recipe are rejected."
        },
        {
          "type": "p",
          "text": "Importing a metadata file without a recipe can attach a template without replacing the draft. An imported recipe document tracks its prior projected JSON hash to detect replacement conflicts. A JSON edit colliding with an opaque entry fails explicitly. Starting or loading another draft clears the template; ordinary edits keep it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "metadata-inspector",
              "label": "Inspect every CBOR field"
            },
            {
              "id": "metadata-types",
              "label": "CBOR types and exact numbers"
            },
            {
              "id": "menus-file",
              "label": "File: import, export and metadata"
            },
            {
              "id": "standard",
              "label": "The current recipe document standard"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:reference-metadata",
              "label": "Metadata actions, paths and types"
            },
            {
              "id": "nav:syntax-metadata",
              "label": "Inspector requests and results"
            }
          ]
        }
      ]
    },
    {
      "id": "metadata-inspector",
      "title": "Inspect every CBOR field",
      "section": "Metadata",
      "summary": "Navigate the actual tree, including values that cannot appear in JSON.",
      "keywords": [],
      "blocks": [
        {
          "type": "steps",
          "items": [
            "Use File → Inscription metadata → Inspect CBOR fields after an import or preview.",
            "Choose the snapshot you want to inspect. Root opens the whole map; Recipe fields opens the recognized recipe subtree.",
            "Open a child, use breadcrumbs, or enter a CBOR path such as [\"gateway\",\"recipe\",\"name\"].",
            "For arrays, use a nonnegative numeric index. For non-text or duplicate map keys, use {\"entry\":N,\"part\":\"key\"} or {\"entry\":N,\"part\":\"value\"}. For tagged content, use {\"tag\":true}.",
            "Page through children. Each page is tied to the exact metadata hash, so entry ordinals cannot silently refer to another file.",
            "Expand Raw CBOR for this node to see its bytes and any explicit preview truncation."
          ]
        },
        {
          "type": "p",
          "text": "The inspector can read a CBOR tree even when its recipe is absent or invalid. document_status valid means a structurally accepted recipe document; it does not mean the executable recipe has passed Validate draft. Inspection never repairs or executes the file."
        },
        {
          "type": "p",
          "text": "Text previews show at most 512 Unicode code points; raw previews show at most 4,096 bytes and report the full size. A truncated preview is not a truncated export. Paths have at most 128 segments; pages contain 1–50 children, default 25."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "metadata-types",
              "label": "CBOR types and exact numbers"
            },
            {
              "id": "limits",
              "label": "Limits: finite work and honest failure"
            },
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "metadata:path_forms",
              "label": "Supported inspector selectors"
            },
            {
              "id": "metadata:actions",
              "label": "Current inspector actions"
            },
            {
              "id": "syntax:metadata_node",
              "label": "Every inspector node field"
            }
          ]
        }
      ]
    },
    {
      "id": "metadata-types",
      "title": "CBOR types and exact numbers",
      "section": "Metadata",
      "summary": "Understand the inspector's type labels before editing a projection.",
      "keywords": [
        "CBOR",
        "type",
        "types",
        "map",
        "array",
        "tag",
        "integer",
        "float",
        "bytes",
        "text"
      ],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Type",
            "Meaning and use"
          ],
          "rows": [
            [
              "unsigned / negative",
              "Exact integer, shown without floating-point conversion."
            ],
            [
              "bytes",
              "An uninterpreted byte string; not automatically UTF-8 text or JSON."
            ],
            [
              "text",
              "A valid text string."
            ],
            [
              "array",
              "An ordered sequence, addressed by numeric index."
            ],
            [
              "map",
              "Key/value entries; keys can be non-text and unknown keys can repeat."
            ],
            [
              "tag",
              "A numbered wrapper around another value; open its tagged content."
            ],
            [
              "bool / null",
              "Boolean or explicit null."
            ],
            [
              "undefined / simple",
              "CBOR values without an ordinary JSON counterpart; retain as opaque outside the recipe."
            ],
            [
              "float",
              "Floating-point value with its width and exact payload bits shown. It is not silently converted into an exact recipe number."
            ]
          ]
        },
        {
          "type": "p",
          "text": "Native CBOR integers span −2^64 through 2^64−1. Larger magnitudes use bignum tags. Metadata integer and normalized decimal coefficients are limited to 4,096 digits; decimal exponents must fit the supported native integer range. Those transport limits do not enlarge the recipe compiler's own literal or program limits."
        },
        {
          "type": "p",
          "text": "New CBOR uses definite containers, shortest argument encodings and map keys sorted by encoded bytes. Unchanged imported opaque entries can retain their original bytes and encodings. These preservation rules do not authorize arbitrary values in the executable recipe."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "metadata",
              "label": "Recipe JSON and inscription metadata"
            },
            {
              "id": "metadata-inspector",
              "label": "Inspect every CBOR field"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "structured-results",
              "label": "Structured results and every fixed member"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "metadata:types",
              "label": "Current metadata type labels"
            },
            {
              "id": "result:cbor_item",
              "label": "Typed CBOR decoder result"
            }
          ]
        }
      ]
    },
    {
      "id": "limits",
      "title": "Limits: finite work and honest failure",
      "section": "Reference concepts",
      "summary": "Look up current limits from the installed build rather than guessing.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "The Limits reference displays live constants for source document size, admitted program size, nesting, expressions, loops, output, state, streaming collections and graph coordinates. These limits apply at different stages. A 2 MiB source document can still exceed the smaller 256 KiB compiled registry admission limit."
        },
        {
          "type": "p",
          "text": "Typed programs have separate per-scope instruction, total instruction, depth, range-iteration and work bounds. Persistent state has limits for touched keys, operations, individual values and total work. Streaming collections use explicit owned/allocation/work accounting. Hitting a limit is an error, not permission to truncate or guess results."
        },
        {
          "type": "p",
          "text": "Metadata has its own 4,000,000-byte, 100,000-node and 128-depth bounds. The UI's preview and paging limits affect display, not the full encoded value. Build-with-AI requests and returned JSON have separate UI limits."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "profiles",
              "label": "Execution profiles and source profiles"
            },
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            },
            {
              "id": "metadata-inspector",
              "label": "Inspect every CBOR field"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:reference-limits",
              "label": "Look up each current compiler and runtime bound"
            },
            {
              "id": "metadata:limits",
              "label": "Separate metadata inspector limits"
            }
          ]
        }
      ]
    },
    {
      "id": "build-with-ai",
      "title": "Build with AI: portable help, local validation",
      "section": "Editor controls",
      "summary": "Use an external assistant without giving it authority over the draft.",
      "keywords": [],
      "blocks": [
        {
          "type": "steps",
          "items": [
            "Open Flow → Build with AI and choose Build an index or Learn the editor.",
            "For Build, describe the desired rows, keys and filters in ordinary language. For Learn, export the step-by-step teaching package.",
            "Preview, copy or download the package and transfer it to your chosen assistant. It contains the installed specification and fingerprint; it does not automatically include your current draft.",
            "For Build, paste or import the assistant's JSON into the separate response buffer.",
            "Validate returned JSON. Fix errors there; the current draft remains intact.",
            "Use as draft is explicit and still respects unsaved changes. Save draft is another separate action."
          ]
        },
        {
          "type": "p",
          "text": "Each export reads the current local context. A failed or unsupported response does not reuse a stale package. Requests are limited to 64 KiB and returned JSON to 2 MiB. External assistants may have smaller input limits. Automatic clipboard permission can fail; manual selection and Markdown download remain available."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            },
            {
              "id": "menus-json",
              "label": "JSON: the complete document"
            },
            {
              "id": "execution",
              "label": "After saving: execution is a separate decision"
            }
          ]
        }
      ]
    },
    {
      "id": "tutorial-bitcoin",
      "title": "Tutorial: transaction IDs and output values",
      "section": "Tutorials",
      "summary": "Build confidence with one row, one key and actual checked definitions.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "Begin with transaction IDs. Your question is: which transactions occur in the source blocks? The table transactions is keyed by txid; its height column records the source block. No filter is needed. In a scalar program a write step maps each chosen field to its output column."
        },
        {
          "type": "steps",
          "items": [
            "Download and import the transaction-ID tutorial below. Inspect its JSON and locate the write operation.",
            "Change only the display name, validate, then save if desired. A name change should not change executable behavior.",
            "Read the expected synthetic row. Notice that it is a test event, not a claim about your local Bitcoin history.",
            "Next inspect the output-values tutorial. Find its outer for_events loop, the kind=output condition and emit operation.",
            "Compare scalar integer height with typed uint value strings. Keep the storage and event contract unchanged.",
            "Use the canvas and Find to trace the output key and value. Finish at validation; do not start indexing for this exercise."
          ]
        },
        {
          "type": "p",
          "text": "The two examples answer different questions. A transaction list says nothing about current outputs; an output-value list says nothing about whether an output has been spent. Use a stateful contract only when your question requires it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "tables",
              "label": "Tables, keys, conflicts and selected outputs"
            },
            {
              "id": "expressions",
              "label": "Values, expressions and types"
            },
            {
              "id": "tutorial-inscriptions",
              "label": "Tutorial: filter inscription reveals"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "example:tutorial-bitcoin",
              "label": "Download transaction-ID tutorial JSON"
            },
            {
              "id": "example:tutorial-output-values",
              "label": "Download checked output-values JSON"
            },
            {
              "id": "tutorial-canvas",
              "label": "Create it with canvas controls"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "source:bitcoin.transaction",
              "label": "Transaction source fields"
            },
            {
              "id": "source:bitcoin.ordered",
              "label": "Typed event fields for output values"
            }
          ]
        }
      ]
    },
    {
      "id": "tutorial-inscriptions",
      "title": "Tutorial: filter inscription reveals",
      "section": "Tutorials",
      "summary": "Keep an exact content-type match and understand what that proves.",
      "keywords": [],
      "blocks": [
        {
          "type": "steps",
          "items": [
            "Download and import the text inscription reveal tutorial. Read its origin, bitcoin.reveal source and sparse history.",
            "Find require. It compares content_type with the literal text/plain. Then write emits ref, height and content_type.",
            "Validate the unchanged example. Its test uses an actual bounded synthetic witness-envelope extraction and checks a matching row.",
            "Change the literal to another exact content type and validate again. This changes the program's filter, not the source inventory.",
            "To inspect metadata separately, read the metadata article before adding cbor.decode/key/scalar expressions. Check missing and invalid values explicitly.",
            "Save if you want to keep your definition; finish without execution."
          ]
        },
        {
          "type": "p",
          "text": "A content-type string can include parameters. Exact text/plain does not match text/plain;charset=utf-8. A useful later improvement is a declared media-type operation in a compatible typed program; do not invent a scalar function that the catalogue does not expose."
        },
        {
          "type": "p",
          "text": "ref identifies a reveal coordinate. It is not a conventional inscription ID, global inscription number or present owner. This example intentionally does not claim those results."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "source-choices",
              "label": "Choose the source that supplies the facts"
            },
            {
              "id": "metadata",
              "label": "Recipe JSON and inscription metadata"
            },
            {
              "id": "tutorial-sats",
              "label": "Tutorial: understand the real Sat FIFO program"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "example:tutorial-inscriptions",
              "label": "Download the checked inscription-filter JSON"
            },
            {
              "id": "source:bitcoin.reveal",
              "label": "Exact reveal source fields and contracts"
            }
          ]
        }
      ]
    },
    {
      "id": "tutorial-sats",
      "title": "Tutorial: understand the real Sat FIFO program",
      "section": "Tutorials",
      "summary": "An advanced read-through of supported state, with a safe validation-only workflow.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "Sat tracking is stateful because spending an output needs the ranges assigned to it earlier. The installed Sat ranges recipe is the working reference here. This tutorial imports and validates that real program; it does not replace a continuous genesis prefix with a recent sample."
        },
        {
          "type": "diagram",
          "nodes": [
            {
              "id": "old",
              "label": "Input ranges",
              "detail": "Read saved outputs/outpoint"
            },
            {
              "id": "stream",
              "label": "FIFO stream",
              "detail": "Concatenate input ranges in order"
            },
            {
              "id": "split",
              "label": "Assign outputs",
              "detail": "Split by each output value"
            },
            {
              "id": "fees",
              "label": "Fees / coinbase",
              "detail": "Carry remaining ranges into the coinbase stream"
            }
          ],
          "edges": [
            {
              "from": "old",
              "to": "stream",
              "label": "read"
            },
            {
              "from": "stream",
              "to": "split",
              "label": "range_split"
            },
            {
              "from": "split",
              "to": "fees",
              "label": "remaining ranges"
            }
          ]
        },
        {
          "type": "steps",
          "items": [
            "Download the Sat tutorial. Confirm source bitcoin.fifo, origin 0, ordered history and bitcoin.sats.cow.v1.",
            "Find the outputs table keyed by outpoint and history table keyed by output. These are required contract shapes, not arbitrary names.",
            "Open the outer event loop. At block_begin, trace coinbase_stream; at transaction events, trace stream, reads, deletes and output assignments.",
            "Find range_split and follow its taken/rest values. The range boundaries use exact uint strings and exclusive end positions.",
            "Inspect the optional history writes. Historical retention is separate from maintaining live output state.",
            "Validate the unchanged definition. Stop here. If no admitted continuous prefix is available, a later actual run needs substantial prerequisite work and separate review."
          ]
        },
        {
          "type": "p",
          "text": "The automated test applies only the bundled genesis and block-one fixtures offline to an isolated temporary generation and checks its prefix. It does not establish a new mainnet result, full inscription ownership or any missing local history. The existing bounded Sat parity tests compare the real program with its native contract."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "storage",
              "label": "Storage contracts: rows, state and snapshots"
            },
            {
              "id": "variables",
              "label": "Variables and scope: names are not magic fields"
            },
            {
              "id": "dependencies",
              "label": "Dependencies, lookups and exports"
            },
            {
              "id": "execution",
              "label": "After saving: execution is a separate decision"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "example:tutorial-sats",
              "label": "Download the checked Sat FIFO JSON"
            },
            {
              "id": "source:bitcoin.fifo",
              "label": "Exact FIFO source contract"
            },
            {
              "id": "result:range_split",
              "label": "taken and rest result members"
            }
          ]
        }
      ]
    },
    {
      "id": "troubleshooting",
      "title": "When something does not work",
      "section": "Start learning",
      "summary": "Use the message and current contract to narrow the problem.",
      "keywords": [],
      "blocks": [
        {
          "type": "table",
          "headers": [
            "Symptom",
            "What to check"
          ],
          "rows": [
            [
              "A field is missing",
              "Check source, event kind and optional status. A missing fact is not zero."
            ],
            [
              "A function is rejected",
              "Check scalar versus typed language, selected source/storage and execution profile."
            ],
            [
              "A graph will not validate",
              "Find unconnected inputs, wrong port types, undeclared tables, cycles or missing variable bindings."
            ],
            [
              "JSON stays available but no canvas appears",
              "The editor cannot safely represent that structure. Keep the JSON and use local validation."
            ],
            [
              "A saved recipe is not running",
              "Saving stores instructions. Configure a track and review execution separately."
            ],
            [
              "A recent stateful start is unavailable",
              "The required continuous prefix or pinned dependency is missing. Do not fabricate a checkpoint."
            ],
            [
              "Metadata is opaque or invalid",
              "Inspect its actual CBOR types and document status. JSON cannot represent every CBOR value."
            ],
            [
              "Several wires look close",
              "Select the exact Find connection entry; inspect endpoints before disconnecting."
            ],
            [
              "Copy package fails",
              "Use the selected manual-copy text or Markdown download."
            ],
            [
              "A tutorial has no result rows",
              "Its editing steps do not execute it. Distinguish validation, saved definition and covered output."
            ]
          ]
        },
        {
          "type": "p",
          "text": "The reference reports current implementation facts and identifies missing explanations. An undocumented entry is not permission to guess behavior. Preserve your exact JSON while investigating a compiler or save error."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "validation",
              "label": "Validate, save and diagnose errors"
            },
            {
              "id": "limits",
              "label": "Limits: finite work and honest failure"
            },
            {
              "id": "menus-help",
              "label": "Help: learn beside the canvas"
            }
          ]
        }
      ]
    },
    {
      "id": "glossary",
      "title": "Glossary in ordinary language",
      "section": "Start learning",
      "summary": "Small definitions for the terms used throughout the editor.",
      "keywords": [],
      "blocks": [
        {
          "type": "p",
          "text": "Use the glossary entries and searchable reference below for terms you meet while editing. Read the actual source and contract beside an individual field: the same short name can mean different things in different contexts."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "nav:concepts",
              "label": "Read the concepts behind these terms"
            }
          ]
        }
      ]
    },
    {
      "id": "tutorial-canvas",
      "title": "Tutorial: make an output-value flow on the canvas",
      "section": "Tutorials",
      "summary": "Create a useful beginner flow through the actual controls, then validate it without running it.",
      "keywords": [
        "beginner",
        "create",
        "outputs",
        "fields"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "This exercise builds a table of output references, values and block heights. It needs no blockchain download because you will stop at validation. The graph starter already supplies a correct event filter and table structure; you will choose the retained fields and identity yourself."
        },
        {
          "type": "steps",
          "items": [
            "Open Flow. In New flow type choose Output values, then select New flow. If the current draft is modified, cancel to keep it or explicitly accept replacement.",
            "Open Edit and set a new ID such as my-first-outputs and a name such as My first output values. Leave the starting block at zero for this editing exercise; this does not start a scan.",
            "Select the Select fields node. Keep ref and value_sats selected, and also select height. Keep ref because the output table uses it as its key.",
            "Select the retained outputs node. Keep the table name outputs, key ref and its retained output enabled.",
            "Trace the graph: Bitcoin transaction events → Output events → Select fields → outputs. The output-event filter ensures the value field is read on the correct event.",
            "Choose Validate draft. If you removed the key field by accident, restore ref and validate again.",
            "Optionally choose Save draft. Reopen it through Recipes to inspect the saved result. Finish here; do not arm a track or start indexing."
          ]
        },
        {
          "type": "p",
          "text": "Expected definition: source bitcoin.ordered, sparse history, rows.json.v1 storage and an outputs table keyed by ref. Its typed program has one outer event loop, tests kind=output and emits the selected ref/value_sats/height members. Program uint values remain exact; sparse output rows serialize them as exact JSON numeric tokens. This describes output creation facts, not unspent balances."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "example:tutorial-output-values",
              "label": "Download the checked output-values example"
            },
            {
              "id": "tables",
              "label": "Tables and keys"
            },
            {
              "id": "canvas",
              "label": "Canvas controls"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-flow",
              "label": "Choose a flow starter"
            },
            {
              "id": "menus-edit",
              "label": "Edit identity and selected nodes"
            },
            {
              "id": "validation",
              "label": "Validate and save the definition"
            }
          ]
        }
      ]
    },
    {
      "id": "structured-results",
      "title": "Read structured results and loop bindings",
      "section": "Reference concepts",
      "summary": "Inspect every fixed result member, then distinguish it from user-defined data.",
      "keywords": [
        "cbor_item",
        "script_tokens",
        "range_split",
        "builder",
        "result",
        "taken",
        "rest",
        "returned object",
        "members",
        "shape",
        "function result",
        "loop binding",
        "status"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "A function returning object can carry a parse state, an amount, bytes or a collection. The member names are part of that specific function's contract. Read state or kind first; a default empty value is not evidence that decoding succeeded. The searchable Result members entries enumerate the current fixed shapes with their types and meanings."
        },
        {
          "type": "table",
          "headers": [
            "Producer",
            "How to read its result"
          ],
          "rows": [
            [
              "cbor_item",
              "Check state=value, then kind. uint is the CBOR numeric argument: a negative integer means -1−uint; for tags it is the tag number. raw preserves the encoded item and rest is the trailing input."
            ],
            [
              "cbor_item.items / pairs",
              "Array children and map keys/values are original CBOR bytes. Decode the selected child explicitly. This preserves non-text keys, duplicate keys and map order."
            ],
            [
              "script_token_at",
              "Check state before using offset/end/opcode/push/data. token, end, out_of_range and malformed are different outcomes. Parsing does not execute script."
            ],
            [
              "script_tokens",
              "complete states whether all bytes tokenized; error_offset marks the stopping position; tokens contains the bounded token-object list."
            ],
            [
              "bytes_brotli",
              "state is value, limit or invalid. bytes is usable only for value. Resource/cancellation errors can still fail the operation."
            ],
            [
              "range_split",
              "taken contains the requested prefix of sats; rest contains the remainder. These are ordered ranges, not left/right members or an unordered set."
            ],
            [
              "destination / payment_destination",
              "Use kind, destination and supported together. An empty destination means that classifier has no supported representation, not an empty balance."
            ],
            [
              "for_each",
              "The loop name binds {index,value}; value keeps the current input item's own type."
            ],
            [
              "for_script_tokens",
              "The loop name also binds {index,value}, where value is a token. The iterator checks the entire script first; a malformed suffix executes else without any body instructions."
            ],
            [
              "groups builder",
              "A frozen groups value is a list of {key,value} entries: key is unique text; value is the accumulated list. grouped_find returns that list or missing."
            ]
          ]
        },
        {
          "type": "p",
          "text": "Some functions deliberately preserve data whose structure is chosen by your program. object_set returns the supplied object's members with one key set. list_append and list_concat preserve input-defined list items. get, object_find and list_at return the selected input value. They cannot have a global list of every possible member name. Their reference descriptions state this explicitly; use the actual input shape and typed-value checks."
        },
        {
          "type": "p",
          "text": "The help checks evaluate small fixed inputs through the current interpreter, compare every documented fixed result member and type, and verify that every currently advertised object/list-producing function has either a checked fixed shape or an explicit input-defined policy. These local checks acquire no Bitcoin data and do not execute an index."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "result:cbor_item",
              "label": "cbor_item members"
            },
            {
              "id": "result:script_token_at",
              "label": "script_token_at members"
            },
            {
              "id": "result:script_tokens",
              "label": "script_tokens members"
            },
            {
              "id": "result:bytes_brotli",
              "label": "bytes_brotli members"
            },
            {
              "id": "result:range_split",
              "label": "range_split members"
            },
            {
              "id": "result:destination",
              "label": "destination members"
            },
            {
              "id": "result:payment_destination",
              "label": "payment_destination members"
            },
            {
              "id": "result:for_each",
              "label": "for_each members"
            },
            {
              "id": "result:for_script_tokens",
              "label": "for_script_tokens members"
            },
            {
              "id": "result:cbor_map_pair",
              "label": "cbor_map_pair members"
            },
            {
              "id": "result:groups_builder_entry",
              "label": "groups_builder_entry members"
            }
          ]
        }
      ]
    },
    {
      "id": "starter-state",
      "title": "State starter: count Bitcoin outputs",
      "section": "Draft starters",
      "summary": "Keep one running total in a typed state table, starting at block 1.",
      "keywords": [
        "state starter",
        "tables",
        "counts",
        "initialTables"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Choose the State starter in File when your result must change as successive input events arrive. The supplied draft is my-output-count, “Output count from block 1”. It uses bitcoin.ordered, ordered history and tables.cow.v1 storage, with origin 1. It counts output events; it does not count transactions, inputs or unspent outputs."
        },
        {
          "type": "steps",
          "items": [
            "For each event, check that kind equals the text output.",
            "Read the counts table at the text key total into old. A missing value means this is the first count.",
            "Set count to typed uint zero, then replace it with old if that value is present.",
            "Write add_money(count, 1) back to counts at total. The table keeps the latest total, rather than emitting a row for every event."
          ]
        },
        {
          "type": "p",
          "text": "The table declaration names counts and its key name. Its stored value in this starter is a uint, not an object with a name property. The uint literals use decimal strings in JSON. This exact starter uses add_money, so its arithmetic obeys that function’s Bitcoin money bound; it is not an unlimited counter. Change the expression deliberately if your own state needs different arithmetic."
        },
        {
          "type": "p",
          "text": "The origin excludes block 0. Ordered state must be built consistently from its declared origin; a sparse selection of unrelated blocks cannot represent the same cumulative total. This is an editable teaching starter, not a live result or an existing UTXO index."
        },
        {
          "type": "p",
          "text": "This command replaces the current draft only after the editor’s replacement guard permits it. Rename its ID and name before saving your own version. Validate checks the definition; saving keeps the recipe. Neither action starts indexing. Review the separate timeline plan before running it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-file",
              "label": "File and the draft replacement guard"
            },
            {
              "id": "validation",
              "label": "Validation, saving and execution"
            },
            {
              "id": "source-choices",
              "label": "Choose the right input facts"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "operations",
              "label": "Read, let, if and put"
            },
            {
              "id": "tables",
              "label": "State tables and row tables"
            },
            {
              "id": "variables",
              "label": "Temporary bindings"
            }
          ]
        }
      ]
    },
    {
      "id": "starter-reveals",
      "title": "Reveal starter: count inscription reveals",
      "section": "Draft starters",
      "summary": "Keep a typed running reveal count from inscription origin 767430.",
      "keywords": [
        "reveal starter",
        "inscriptions",
        "initialReveals"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Choose the Reveal starter in File when you want state over inscription reveal events. The supplied draft is my-reveal-count, “Reveal count from inscription origin”. It uses the typed bitcoin.reveal source with ordered history, tables.cow.v1 storage and origin 767430."
        },
        {
          "type": "p",
          "text": "For every reveal event, it reads counts at the text key total, starts from typed uint zero when the row is missing, and puts add_money(count, 1) back at the same key. Unlike the output-count starter, it needs no kind == output condition: every event supplied by this contract is a reveal. The table key declaration is name; the stored value is a uint."
        },
        {
          "type": "p",
          "text": "This counts supplied reveal occurrences. It does not establish current ownership, follow transfers, decode every content body or calculate Sat identities. Reveal fields such as body and content_type are typed bytes on this ordered contract; the separate scalar inscription source uses different field types. Consult the exact contract before adding filters."
        },
        {
          "type": "p",
          "text": "The source needs verified block data and reveal extraction for the selected origin and subsequent ordered history. The same checked add_money bound as the State starter applies. The template does not fetch data, begin extraction or start indexing when opened."
        },
        {
          "type": "p",
          "text": "This command replaces the current draft only after the editor’s replacement guard permits it. Rename its ID and name before saving your own version. Validate checks the definition; saving keeps the recipe. Neither action starts indexing. Review the separate timeline plan before running it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-file",
              "label": "File and the draft replacement guard"
            },
            {
              "id": "validation",
              "label": "Validation, saving and execution"
            },
            {
              "id": "source-choices",
              "label": "Choose the right input facts"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "starter-state",
              "label": "Understand the counter instructions"
            },
            {
              "id": "source:bitcoin.reveal",
              "label": "All reveal contracts and field bindings"
            },
            {
              "id": "tutorial-inscriptions",
              "label": "Inscription row tutorial"
            }
          ]
        }
      ]
    },
    {
      "id": "starter-headers",
      "title": "Header starter: rows from verified headers",
      "section": "Draft starters",
      "summary": "Emit one header row keyed by block height without requesting a full block body.",
      "keywords": [
        "header starter",
        "initialHeaders",
        "bitcoin.header"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Choose the Header starter in File for header-level facts such as time, difficulty bits or previous-block links. The draft is my-header-history, “My header history”, with source bitcoin.header, origin 0, sparse history and rows.json.v1 storage."
        },
        {
          "type": "p",
          "text": "The program loops over supplied header events and emits to headers. Its ref is decimal_format(height), so height 1 becomes the text key “1”. Each emitted object contains ref plus height, block, previous_block, merkle_root, version, time, bits, nonce and raw_header. The table’s declared key is ref."
        },
        {
          "type": "p",
          "text": "A header is the 80-byte block header. It has no transaction list or output values. This source uses the selected header authority; a header row alone does not establish that the complete block body has been obtained or fully consensus validated. Sparse history allows evaluated heights to be retained independently; missing coverage is not a row with zero values."
        },
        {
          "type": "p",
          "text": "This command replaces the current draft only after the editor’s replacement guard permits it. Rename its ID and name before saving your own version. Validate checks the definition; saving keeps the recipe. Neither action starts indexing. Review the separate timeline plan before running it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-file",
              "label": "File and the draft replacement guard"
            },
            {
              "id": "validation",
              "label": "Validation, saving and execution"
            },
            {
              "id": "source-choices",
              "label": "Choose the right input facts"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "source:bitcoin.header",
              "label": "Header source reference"
            },
            {
              "id": "starter-blocks",
              "label": "Use complete block facts instead"
            },
            {
              "id": "starter-bodies",
              "label": "Understand a hash-keyed body"
            }
          ]
        }
      ]
    },
    {
      "id": "starter-blocks",
      "title": "Block starter: complete blocks keyed by height",
      "section": "Draft starters",
      "summary": "Emit a row with verified full-block bytes and dimensions at each selected height.",
      "keywords": [
        "block starter",
        "initialBlocks",
        "bitcoin.block",
        "raw blocks"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Choose the Block starter in File when your result needs the full serialized block as well as its chain height. The draft is my-raw-blocks, “My Raw blocks”, with source bitcoin.block, origin 0, sparse history and rows.json.v1 storage."
        },
        {
          "type": "p",
          "text": "The program emits to blocks, using decimal_format(height) as the text ref. It keeps ref, height, block, raw_header, raw_block, body_sha256, transaction_count, serialized_bytes, stripped_bytes and weight. This is one whole-block event, not one event per transaction or output."
        },
        {
          "type": "p",
          "text": "Complete verified block bytes must be available for this source. The raw_block field can be large; storing it in JSON rows has a different size and purpose from saving a small projection of block statistics. Remove fields deliberately if your recipe only needs dimensions. This draft is not the native Raw Blocks retention control and does not enable retention or downloads by itself."
        },
        {
          "type": "p",
          "text": "The height-keyed row associates the body with the selected chain position. If you need a body identified only by its hash, compare the Body starter; if header facts are enough, use the lighter Header starter."
        },
        {
          "type": "p",
          "text": "This command replaces the current draft only after the editor’s replacement guard permits it. Rename its ID and name before saving your own version. Validate checks the definition; saving keeps the recipe. Neither action starts indexing. Review the separate timeline plan before running it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-file",
              "label": "File and the draft replacement guard"
            },
            {
              "id": "validation",
              "label": "Validation, saving and execution"
            },
            {
              "id": "source-choices",
              "label": "Choose the right input facts"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "source:bitcoin.block",
              "label": "Block source reference"
            },
            {
              "id": "starter-headers",
              "label": "Header-only rows"
            },
            {
              "id": "starter-bodies",
              "label": "Body rows keyed by hash"
            }
          ]
        }
      ]
    },
    {
      "id": "starter-bodies",
      "title": "Body starter: complete bodies keyed by hash",
      "section": "Draft starters",
      "summary": "Emit hash-keyed verified block bodies without claiming an event height.",
      "keywords": [
        "body starter",
        "initialBodies",
        "bitcoin.block_body",
        "raw bodies"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Choose the Body starter in File when the block hash should identify your retained row. The draft is my-block-bodies, “My Raw bodies”, with source bitcoin.block_body, origin 0, sparse history and rows.json.v1 storage."
        },
        {
          "type": "p",
          "text": "The program emits to bodies. The text block hash is both the table key and the emitted ref. Its object keeps ref, block, raw_header, raw_block, body_sha256, transaction_count, serialized_bytes, stripped_bytes and weight. There is deliberately no height field in this source event or starter row."
        },
        {
          "type": "p",
          "text": "This source requires complete verified block bytes. A hash identifies those bytes; it does not by itself claim a chain height or current canonical membership. If your index needs an explicit height-to-body association, choose the Block starter instead. raw_block makes these rows large, so keep it only when your result needs the actual serialized body."
        },
        {
          "type": "p",
          "text": "Opening, editing or validating this starter does not create the native Raw Bodies index, retain new block data or start a download. Its row table is a recipe output with the source and storage contract shown here."
        },
        {
          "type": "p",
          "text": "This command replaces the current draft only after the editor’s replacement guard permits it. Rename its ID and name before saving your own version. Validate checks the definition; saving keeps the recipe. Neither action starts indexing. Review the separate timeline plan before running it."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-file",
              "label": "File and the draft replacement guard"
            },
            {
              "id": "validation",
              "label": "Validation, saving and execution"
            },
            {
              "id": "source-choices",
              "label": "Choose the right input facts"
            }
          ]
        },
        {
          "type": "links",
          "items": [
            {
              "id": "source:bitcoin.block_body",
              "label": "Body source reference"
            },
            {
              "id": "starter-blocks",
              "label": "Height-keyed complete blocks"
            },
            {
              "id": "storage",
              "label": "Storage and output contracts"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-wizard",
      "title": "Wizard: build a recipe one decision at a time",
      "section": "Editor controls",
      "summary": "Choose records or running totals, review their meaning, then validate before replacing your editable draft.",
      "keywords": [
        "wizard",
        "beginner",
        "questions",
        "create",
        "guided"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Open Wizard in the tools bar, or choose Build a recipe with the Wizard on the guide home. The Wizard explains each choice and checks available paths against the installed compiler catalogue. Your answers stay separate from the editor until you explicitly use the validated recipe. Visiting another tools page keeps those answers."
        },
        {
          "type": "steps",
          "items": [
            "Choose the result you want. Individual rows keep records you can look up later. A running total keeps a value and updates it as more events match.",
            "Choose the source. For example, choose inscription reveals to read fields carried by the inscription envelope. A running input count instead asks how to group matching inputs.",
            "For reveal rows, choose Keep metadata to retain the encoded metadata bytes. The reveal reference identifies each row. The metadata_hex column holds the tag’s bytes as hexadecimal text. A reveal without the metadata tag is skipped. The bytes can be inspected separately if you need to read their contents.",
            "Choose a filter when you want a subset. Selecting a field comparison brings up the values and comparisons available for that field. When you keep every item, the Wizard can skip those questions.",
            "For a running output total, choose whether to count outputs or add their values in satoshis. Other running counts can go straight to grouping and the start height. A group first appears when an event matches.",
            "Review the columns or measure, key, filter, history and dependency choices. The Wizard fills in the sole supported choice. Use the change controls where another answer is available. Back returns to a relevant question and keeps compatible answers.",
            "Validate the recipe to check the exact JSON with the installed compiler. Use this recipe asks before replacing your current draft. Open Output to test the result, or continue editing in JSON or Flow."
          ]
        },
        {
          "type": "p",
          "text": "Validate recipe checks the exact JSON with the installed compiler and asks it to describe the output. Changing an answer invalidates that receipt. Use this recipe always asks before replacement, including when the current editor is clean. Cancel keeps the draft and answers. Accepted recipes open in JSON as unsaved drafts; File saves separately and indexing still needs its own reviewed timeline plan."
        },
        {
          "type": "p",
          "text": "A planned output shape is inferred from your choices; a compiler output shape comes from the installed implementation. Literal examples or typed placeholders explain the structure. They are not observed blockchain results. Use Output to test supported drafts against a small verified sample or locally available input."
        },
        {
          "type": "p",
          "text": "A running output-value sum adds matching output values; it does not subtract spends and is not a wallet balance or UTXO set. An input reference does not establish its value. Transaction locations contain identity and location rather than decoded inputs and outputs. Inscription row content_type is text, while the typed reveal state contract exposes bytes. Body rows use the block hash and make no event-height claim."
        },
        {
          "type": "p",
          "text": "Continue in JSON opens the existing editable draft without implicitly copying unfinished Wizard answers. Read the relevant guide opens the explanation for the current choice. If the Wizard cannot express your dependency, calculation or control flow, use those tools to design it deliberately."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "first-index",
              "label": "Choose the question your index should answer"
            },
            {
              "id": "source-choices",
              "label": "Sources and field contracts"
            },
            {
              "id": "tables",
              "label": "Rows and remembered state"
            },
            {
              "id": "dependencies",
              "label": "Pinned dependencies and coverage"
            },
            {
              "id": "menus-output",
              "label": "Understand and test output"
            },
            {
              "id": "menus-file",
              "label": "Save or import a draft"
            }
          ]
        }
      ]
    },
    {
      "id": "menus-output",
      "title": "Output: inspect the shape and test a small input",
      "section": "Editor controls",
      "summary": "Read the exact draft’s output contract, then explicitly compute temporary results from bounded verified input.",
      "keywords": [
        "output",
        "preview",
        "test",
        "sample",
        "schema",
        "cancel"
      ],
      "blocks": [
        {
          "type": "p",
          "text": "Open Output to see what the current editor text produces. The page automatically asks the compiler to describe that exact draft and shows table names, keys, columns and types where they can be established. Literal illustrations and typed placeholders explain structure; they are kept separate from computed rows. Merely opening Output does not test data."
        },
        {
          "type": "steps",
          "items": [
            "Review the output shape and any diagnostic. Apply pending guided changes before testing so the preview uses the draft you intend.",
            "Choose Verified input: a bundled genesis or Block 1 sample, listed verified retained input, or Enter a local block height. Bundled samples test one block. Local input can test one or two consecutive blocks when available.",
            "Choose Test exact draft to run the supported program against that small input in memory. The preview reads available verified bytes and does not fetch missing data.",
            "Read the status, input provenance, table/key/computed-value rows and processing counts. The exact draft SHA-256 binds displayed results to the text used for the test.",
            "Choose Cancel test to stop an in-flight request. Changing the draft or input, leaving Output, or closing its tools page cancels the current test and prevents an outdated response from replacing the new view."
          ]
        },
        {
          "type": "p",
          "text": "Computed preview contains actual rows from the stated inputs. Valid empty result means the program was valid and emitted no rows; it is different from missing input, a failed filter expression or unavailable history. A bundled sample says what that small block produces, not what a later chain interval will produce. A count of two local blocks requires both verified inputs; it is not permission to scan for them."
        },
        {
          "type": "table",
          "headers": [
            "Boundary",
            "Current limit"
          ],
          "rows": [
            [
              "Input blocks",
              "At most 2; bundled samples use 1"
            ],
            [
              "Serialized input",
              "4 MiB per block"
            ],
            [
              "Source events",
              "4,096"
            ],
            [
              "Displayed rows",
              "100"
            ],
            [
              "One output row",
              "64 KiB"
            ],
            [
              "All output rows",
              "256 KiB"
            ],
            [
              "Time",
              "2 seconds"
            ]
          ]
        },
        {
          "type": "p",
          "text": "The installed preview reports these bounds with its input inventory. Preview limit reached can include explicitly labelled partial computed rows captured before a limit. Do not treat those rows as complete output. Keep the diagnostic and provenance when comparing a preview with a later index run."
        },
        {
          "type": "p",
          "text": "Computed rows appear under their table names. Compare fields by column or expand a row to read its exact JSON. Missing fields, null, false and empty strings are displayed distinctly."
        },
        {
          "type": "p",
          "text": "When a computed column carries the inscription envelope’s metadata bytes, choose Inspect metadata beside the row. Open a map entry or array element to see its CBOR type and value. Duplicate and non-text keys have separate entries. You can copy the full original hexadecimal encoding even when the bytes cannot be decoded."
        },
        {
          "type": "p",
          "text": "Dependency required, Continuous history required and Snapshot required mean that the chosen tiny input cannot provide the evidence or prior state this program needs. External pinned dependencies, missing prior state and unsupported contracts remain diagnostics; the preview does not run another recipe, reconstruct a history prefix or fabricate a snapshot. Input precedes the recipe’s start height also differs from an empty result."
        },
        {
          "type": "p",
          "text": "Preview execution is temporary and separate from saved indexes. It does not save the draft, alter a saved revision, arm consumers, publish rows into an index or start timeline indexing. A successful sample test supplements compiler validation; it does not prove every future block or data-dependent branch will succeed."
        },
        {
          "type": "links",
          "items": [
            {
              "id": "menus-wizard",
              "label": "Build a recipe through the Wizard"
            },
            {
              "id": "validation",
              "label": "Validation, saving and execution"
            },
            {
              "id": "dependencies",
              "label": "Why a dependency can be unavailable"
            },
            {
              "id": "limits",
              "label": "Runtime and resource limits"
            },
            {
              "id": "execution",
              "label": "Review an indexing run"
            }
          ]
        }
      ]
    }
  ],
  "fieldDescriptions": {
    "gateway.recipe.execution_profile": "Optional public interpreter profile. Omit for the existing bounded behavior; gateway-ordered-streaming-v2 enables its declared streaming operations.",
    "gateway.recipe.flow": "Optional canvas graph bound to this same executable definition. A graph cannot silently override a different program.",
    "gateway.recipe.ordered": "Typed program object containing steps. Use it instead of scalar steps when a typed storage contract is selected.",
    "gateway.recipe.storage": "Exact admitted storage contract name. It determines state, output and source restrictions.",
    "gateway.recipe.version": "Integer 1 for the current public nested recipe standard.",
    "gateway.recipe.id": "Local identifier: 1–64 lowercase letters/digits/underscore/hyphen, starting with a letter or digit. Choose your own nonreserved ID.",
    "gateway.recipe.name": "Human-readable display name. Naming a recipe does not grant protocol behavior.",
    "gateway.recipe.source": "Exact source ID from the installed catalogue, such as bitcoin.transaction or bitcoin.events.",
    "gateway.recipe.origin": "Nonnegative first permitted source block. It is a lower bound, not an acquisition command; fixed genesis contracts require zero.",
    "gateway.recipe.history": "Coverage model admitted for the source/storage combination: sparse, ordered or projection.",
    "gateway.recipe.dependencies": "Pinned parent exports/checkpoints with exact identity, coverage and type contracts.",
    "gateway.recipe.lookups": "Declared read-only installed source-point bindings.",
    "gateway.recipe.exports": "Named result contracts that dependent recipes may read where supported.",
    "gateway.recipe.tables": "Declared output or state tables. Their names, keys and allowed operations depend on storage.",
    "gateway.recipe.steps": "Scalar sparse instructions. Do not combine these with a typed ordered program.",
    "table.name": "Declared table name referenced by output/state operations.",
    "table.key": "Key column or fixed contract key label. Scalar rows must contain a nonempty text value in this column.",
    "table.on_conflict": "Empty/omitted rejects duplicates under the row contract; identical permits exactly identical duplicate rows where supported. It is not overwrite.",
    "scalar_expression.literal": "A JSON literal value. Exact integers and decoded values remain subject to compiler limits.",
    "scalar_expression.field": "Array of source-field path segments, for example [\"properties\",\"status\"].",
    "scalar_expression.variable": "Name previously bound by scalar let.as.",
    "scalar_expression.call": "Exact scalar function name from this source's catalogue.",
    "scalar_expression.args": "Expressions in the function's declared positional argument order.",
    "scalar_step.op": "Scalar instruction name: let, require or write.",
    "scalar_step.as": "Variable name bound by let.",
    "scalar_step.test": "Boolean expression for require. False filters this event.",
    "scalar_step.value": "Expression evaluated by let.",
    "scalar_step.table": "Declared output table name for write.",
    "scalar_step.row": "Map of output column names to scalar expressions. Include the declared key column.",
    "dependency.name": "Local dependency alias used by the recipe.",
    "dependency.scope": "Binding scope, such as a supported saved or builtin reference; it is not network access authority.",
    "dependency.instance": "Exact parent instance identifier.",
    "dependency.revision": "Pinned parent revision; do not substitute a different saved document.",
    "dependency.semantic_hash": "Pinned parent's executable fingerprint.",
    "dependency.export": "Named export/checkpoint offered by the parent contract.",
    "dependency.coverage": "Required relationship such as same_block, snapshot or snapshot_delta; only supported combinations compile.",
    "dependency.type": "Declared exported value or checkpoint type.",
    "lookup.name": "Local alias for this read-only point lookup.",
    "lookup.source": "Exact source-point contract offered by the installed binding.",
    "lookup.provider": "Installed provider identifier. Not an arbitrary URL or credential.",
    "lookup.revision": "Exact provider revision from its advertised binding.",
    "lookup.semantic_hash": "Executable identity of the provider contract.",
    "lookup.key": "Declared lookup key shape.",
    "lookup.type": "Declared lookup result type.",
    "export.name": "Name exposed to a dependent recipe.",
    "export.kind": "Supported export contract, such as same_block. It does not schedule a dependent run.",
    "export.table": "Declared source table for the export.",
    "export.column": "Row column exposed by a scalar export.",
    "export.type": "Exact exposed value type; emitted values must match it.",
    "flow.version": "Graph format version: 1 for simple projections, 2 for the general program graph. Separate from recipe version.",
    "flow.nodes": "Node configurations, identities and layout coordinates.",
    "flow.edges": "Directed connections between compatible node ports.",
    "flow_node.id": "Unique node identifier inside this graph.",
    "flow_node.kind": "Node role; allowed configuration fields depend on the kind.",
    "flow_node.x": "Signed whole-pixel layout coordinate, bounded by the displayed flow limit.",
    "flow_node.y": "Signed whole-pixel layout coordinate, bounded by the displayed flow limit.",
    "flow_node.source": "Exact Bitcoin/dependency source selected by a source node.",
    "flow_node.fields": "Selected projection fields or object member names, depending on the node kind.",
    "flow_node.table": "Declared table/sink name associated with this node.",
    "flow_node.key": "Table key column/contract label.",
    "flow_node.enabled": "Whether this declared output is selected for executable retention.",
    "flow_node.storage": "Source node's exact typed storage contract; absent for scalar sparse flow.",
    "flow_node.execution_profile": "Source node's admitted public execution profile.",
    "flow_node.builder_kind": "Streaming builder type: list, bytes or groups; only builder_begin uses it.",
    "flow_node.as": "Streaming result variable used by builder_add or builder_freeze.",
    "flow_node.op": "Operation executed by a step node.",
    "flow_node.name": "Variable name or node-specific local binding name.",
    "flow_node.path": "Source-field path segments; typed event fields have one segment.",
    "flow_node.function": "Declared function called by this value node.",
    "flow_node.literal": "Fixed scalar or typed literal appropriate to the source/storage language.",
    "flow_node.conflict": "Graph's table conflict choice, serialized to the table's on_conflict field.",
    "flow_node.dependency": "Complete pinned dependency declaration for this binding node.",
    "flow_node.lookup": "Complete installed point-lookup declaration for this binding node.",
    "flow_node.export": "Complete supported export declaration for this binding node.",
    "flow_edge.from": "Exact source node ID.",
    "flow_edge.to": "Exact destination node ID.",
    "flow_edge.from_port": "Named output port, such as value, entry, next, body, else, declare or table.",
    "flow_edge.to_port": "Named compatible input, such as in, expr, key, table, arg:N, member:name or a source declaration slot.",
    "ordered_instruction.op": "Typed operation name allowed by the selected source/storage/profile.",
    "ordered_instruction.name": "Variable, loop or builder name according to the operation.",
    "ordered_instruction.table": "Declared table, read-only binding or supported native sink name.",
    "ordered_instruction.expr": "The operation's main typed expression.",
    "ordered_instruction.key": "Typed key expression for table access/emission or a groups-builder key.",
    "ordered_instruction.body": "Nested instructions for the loop or true branch.",
    "ordered_instruction.else": "Optional alternate branch supported by if or script-token iteration.",
    "ordered_instruction.kind": "Builder kind for builder_begin: list, bytes or groups.",
    "ordered_instruction.as": "Result variable for builder_freeze, or optional prior-length result of builder_add.",
    "typed_value.kind": "Exactly one declared kind: missing, text, uint, bool, bytes, object, ranges or list.",
    "typed_value.text": "Text payload when kind is text.",
    "typed_value.uint": "Canonical uint64 decimal string, not a JSON number; no sign or leading zeroes except zero.",
    "typed_value.bool": "Boolean payload when kind is bool.",
    "typed_value.bytes": "Base64-encoded bytes when kind is bytes.",
    "typed_value.object": "Map of member names to typed values when kind is object.",
    "typed_value.ranges": "Ordered array of start/end intervals when kind is ranges.",
    "typed_value.list": "Array of typed values when kind is list.",
    "range.start": "Inclusive sat-ordinal interval beginning as a canonical decimal uint string.",
    "range.end": "Exclusive interval end as a canonical decimal uint string. Must satisfy the installed interval checks.",
    "metadata_request.action": "encode, decode or inspect; each accepts only its relevant fields.",
    "metadata_request.recipe_json": "Complete nested JSON document string for encode. This is an API transport field, not an embedded metadata recipe wrapper.",
    "metadata_request.metadata_hex": "Whole CBOR container represented as hexadecimal text.",
    "metadata_request.previous_recipe_sha256": "Previous projected JSON fingerprint required when replacing an existing imported metadata document.",
    "metadata_request.path": "Inspection path segments: text keys, array indexes, explicit entry selectors or tagged-content selectors.",
    "metadata_request.offset": "Nonnegative first child offset for inspection paging.",
    "metadata_request.limit": "Child page size; default 25, valid 1–50.",
    "metadata_request.metadata_sha256": "Optional expected whole-container fingerprint; mismatch rejects inspection/replacement against different bytes.",
    "metadata_response.version": "1 when a recipe is present, otherwise 0; not a codec selector inside the document.",
    "metadata_response.has_recipe": "Whether the recognized namespace contains a recipe document.",
    "metadata_response.recipe_json": "Normalized projected namespaced JSON when a recipe is present.",
    "metadata_response.json_sha256": "Fingerprint of the exact returned projected JSON UTF-8 text.",
    "metadata_response.metadata_hex": "Complete encoded CBOR bytes in hexadecimal.",
    "metadata_response.metadata_sha256": "SHA-256 of the whole CBOR container.",
    "metadata_response.opaque_paths": "Locations of CBOR entries omitted from JSON projection but retained in the template.",
    "metadata_inspection.version": "Recognized recipe version information; inspection remains separate from executable compilation.",
    "metadata_inspection.has_recipe": "Whether a recognized recipe namespace is present.",
    "metadata_inspection.metadata_sha256": "Whole-container hash binding path selectors and paging to this exact snapshot.",
    "metadata_inspection.document_status": "valid, absent or invalid structural recipe-document status. Valid is not compiler admission.",
    "metadata_inspection.document_error": "Optional explanation of structural document rejection.",
    "metadata_inspection.path": "Normalized path to the inspected node.",
    "metadata_inspection.node": "Selected node type, summary and bounded raw bytes.",
    "metadata_inspection.children": "Current page of actual child entries, including explicit selectors for non-text/duplicate keys.",
    "metadata_inspection.offset": "First child index in this page.",
    "metadata_inspection.total_children": "Total child count for the selected node.",
    "metadata_inspection.next_offset": "Next page's first child index when more children remain.",
    "metadata_summary.type": "Actual CBOR type: unsigned, negative, bytes, text, array, map, tag, bool, null, undefined, float or simple.",
    "metadata_summary.display": "Bounded readable summary; do not mistake it for the complete raw value.",
    "metadata_summary.child_count": "Number of direct children in the inspected node.",
    "metadata_summary.float_width": "Encoded floating-point width when the node is a float.",
    "metadata_summary.float_bits": "Exact floating-point payload bits, preserved without numeric guessing.",
    "metadata_summary.tag": "CBOR tag number as text; inspect its content separately.",
    "metadata_summary.indefinite": "Whether the original container used indefinite-length encoding.",
    "metadata_node.raw_hex": "Bounded raw CBOR bytes of this selected node in hexadecimal.",
    "metadata_node.raw_bytes": "Full raw node byte count, including bytes omitted from preview.",
    "metadata_node.raw_truncated": "Whether raw_hex is only a preview. The full metadata container remains available.",
    "metadata_child.label": "Readable child label; the segment is the authoritative navigation selector.",
    "metadata_child.segment": "Path selector opening this actual child's value.",
    "metadata_child.key_segment": "Optional selector opening a map entry's actual key, including non-text or duplicate keys.",
    "metadata.actions": "Encode or decode a recipe document, inspect its CBOR tree, or inspect the CBOR value carried by a computed inscription row.",
    "metadata.types": "Actual CBOR node types visible in the inspector. Some have no JSON representation and stay opaque outside gateway.recipe.",
    "metadata.path_forms": "Supported precise selectors for text keys, array positions, arbitrary map entries and tagged content.",
    "metadata.limits": "Installed CBOR byte/node/depth, exact-number, paging and preview limits. Display truncation does not truncate the full container.",
    "metadata.namespace": "Exact case-sensitive executable namespace, gateway.recipe.",
    "metadata.note": "Scope of metadata operations: representation and inspection are separate from compiler validation and execution."
  },
  "operationDescriptions": {
    "let": "Evaluate value (scalar) or expr (typed), then bind as (scalar) or name (typed). A variable must be available before use.",
    "require": "Evaluate a boolean. Scalar false filters the event; typed false fails the source unit. Use if for optional typed branching.",
    "write": "Scalar output: table names a declared table and row maps column names to scalar expressions. The key column must be valid nonempty text.",
    "for_events": "The single outer typed event loop. Its body receives the current source event; event iteration cannot be nested.",
    "for_range": "Repeat body for a bounded unsigned count from expr, binding name to the current index.",
    "for_each": "Iterate a list from expr and bind name to an object containing index and value. This is not a source event loop.",
    "if": "Evaluate boolean expr; execute body when true and optional else when false. Variable availability must remain valid across control paths.",
    "read": "Read a table/key and bind name. The selected table may be state or an admitted read-only dependency/lookup; absent data is not invented.",
    "put": "Write expr to table/key in an admitted persistent-state contract.",
    "delete": "Remove table/key in an admitted persistent-state contract.",
    "emit": "Emit expr at table/key to a sparse row output or specifically allowed native sink.",
    "builder_begin": "Streaming only: create a named list, bytes or groups builder. It is temporary mutable state.",
    "builder_add": "Streaming only: append expr to a named builder; groups also uses a key. Optional as records prior length where the contract permits.",
    "builder_freeze": "Streaming only: freeze the named builder to the immutable value named by as before publishing.",
    "builder_drop": "Streaming only: discard the named live builder.",
    "for_script_tokens": "Streaming only: iterate script bytes from expr, binding name to each token. The explicit body/else behavior and returned token state must be respected."
  },
  "functionDescriptions": {
    "bytes_arc4": "Transform payload bytes with a 1–256-byte key and an ARC4 stream starting at byte zero. Use this for reading historical carriers. Check state before using the returned bytes.",
    "json_item": "Read one UTF-8 JSON value. Choose whether trailing bytes are allowed. Inspect kind and state, use exact number text, and traverse original child bytes in the order received.",
    "leb128_u128": "Read one unsigned LEB128 integer at a byte offset. Check state before using its exact decimal string, high and low 64-bit words, or next offset.",
    "eq": "Compare two compatible scalar values for equality. The accepted types differ between scalar and typed programs; this is not a recursive arbitrary-object comparison.",
    "not": "Invert a boolean. Use it when a condition must be false.",
    "and": "Return the boolean conjunction of two conditions. Supply boolean expressions, not text or numbers.",
    "or": "Return the boolean disjunction of two conditions. Check the declared arguments rather than assuming truthy conversions.",
    "present": "Test whether a value exists. Use it before consuming optional fields or lookup results. It does not prove a scalar decoded value is valid.",
    "valid": "Scalar language: test whether a value is valid, separately from whether it is present. Useful after decoding metadata.",
    "dependency.lookup": "Scalar language: read a key from the named pinned dependency. Missing key and unavailable parent coverage are distinct; the latter prevents evaluation.",
    "cbor.decode": "Scalar language: decode CBOR supplied as hex text. The result can be missing or invalid; use present and valid checks.",
    "cbor.key": "Scalar language: find a supported scalar map key in a decoded CBOR value. The result remains CBOR and can be missing or invalid.",
    "cbor.index": "Scalar language: select an array item by integer index from decoded CBOR. Check presence and validity before conversion.",
    "cbor.scalar": "Scalar language: project a supported CBOR scalar into text, boolean, null, integer or bytes. Arrays, maps and unsupported values are not ordinary scalar matches.",
    "grouped_find": "Streaming profile: look up a group in entries produced by the supported groups-builder representation. It is not an arbitrary table or source lookup. Returns the matched groups entry's value list, whose items are defined by the values you accumulated; returns missing for an absent key. The frozen entry wrapper is documented as groups_builder_entry.",
    "cbor_item": "Decode one CBOR item from bytes, returning a structured result with parse state and evidence. allow_trailing explicitly controls whether extra bytes are allowed; inspect the returned fields before using the value.",
    "bytes_brotli": "Decode Brotli bytes under the explicit max_output bound and interpreter resource accounting. Inspect its structured result; it does not classify inscription ownership or content validity.",
    "mul_uint": "Multiply unsigned integers with checked overflow. A result outside uint64 fails instead of wrapping.",
    "bit_and": "Apply a bitwise AND to two uint values. Useful for declared flag/mask calculations.",
    "uint_bytes_le": "Encode a uint in the requested little-endian byte width when representable. Check the result rather than assuming an arbitrary width is valid.",
    "bytes_sha256": "Hash the supplied bytes with SHA-256 and return bytes. Hashing identifies content; it does not establish source authority.",
    "bytes_reverse": "Return bytes in reverse order. Use only where the wire format calls for it, such as a specific hash byte order.",
    "bytes_trim_end": "Remove matching trailing byte values. It does not strip arbitrary whitespace unless that exact byte is supplied.",
    "object_set": "Return an object with the supplied member value. This constructs a value, not a persistent table mutation. Input-defined object shape: returns the supplied object's members with the requested key set to the supplied value. Member names and nested values are defined by your recipe; there is no global fixed result schema.",
    "script_token_at": "Read a script token at a byte offset and return its structured parse state, positions and payload. It parses syntax; it does not execute Bitcoin script.",
    "script_tokens": "Materialize a bounded script-token result. Large scans should use the admitted streaming iterator; malformed token state is explicit.",
    "bytes_utf8": "Decode valid UTF-8 bytes to text; invalid encodings produce an unavailable result rather than replacement characters.",
    "bytes_hex": "Encode bytes as hexadecimal text. The result is text, not the original bytes type.",
    "bytes_u64_le": "Decode at most eight little-endian bytes as uint. An oversized byte string has no uint result.",
    "list_append": "Return a list with one additional value. Repeated immutable copying consumes work and allocation budgets; streaming builders can be appropriate for larger accumulation. Input-defined list items: preserves the input items and appends the supplied typed value. Items may have different kinds; inspect each declared kind before use.",
    "list_concat": "Join two lists in order within collection and work limits. Input-defined list items: joins left and right in order without inventing an object-member schema.",
    "object_find": "Look up a member without requiring it to exist. Use presence checks when absence is expected; get is the stricter accessor. Returns the optional object member's typed value or missing. Nested fields are input-defined.",
    "get": "Read a required member from an object. A missing member is an error. Use object_find for optional membership. Returns exactly the required object member's typed value. Its nested fields are defined by the input object; a missing required member is an error.",
    "add_uint": "Add uint values with checked uint64 overflow. It performs no implicit text conversion.",
    "sub_uint": "Subtract uint values with checked underflow. Negative results are not representable.",
    "add_money": "Add monetary uint values under the installed Bitcoin amount checks. This is exact amount arithmetic, not display-unit conversion.",
    "sub_money": "Subtract monetary uint values under the installed Bitcoin amount checks. Invalid monetary results fail.",
    "less_equal": "Compare two uint values and return a boolean. Useful for bounds and amount comparisons.",
    "outpoint": "Construct the canonical transaction-output key from txid and vout. Use it for contracts keyed by the spent or created outpoint.",
    "output_ref": "Construct the source-coordinate reference from block height, transaction index and output index. It is distinct from a txid:vout outpoint.",
    "input_ref": "Construct an input source-coordinate reference from height, transaction index and input index.",
    "inscription_ref": "Construct an inscription reveal-coordinate reference from height, transaction index and envelope index. This does not manufacture a conventional inscription ID or ownership result.",
    "bytes_length": "Return the byte count, not a Unicode character count.",
    "bytes_ascii": "Decode bytes only when all are ASCII. Non-ASCII bytes produce missing, not a guessed string.",
    "bytes_slice": "Take bytes from inclusive start to exclusive end. Invalid bounds produce missing.",
    "bytes_concat": "Join two byte strings in order within value and work bounds.",
    "bytes_equal": "Compare byte strings exactly.",
    "bytes_find": "Find the first exact byte subsequence; return its zero-based offset or missing if absent.",
    "bytes_find_fold_ascii": "Find the first subsequence using ASCII letter case folding. It is not Unicode case-insensitive matching.",
    "decimal_parse": "Parse canonical nonnegative ASCII decimal bytes into uint64. Empty text, signs, leading zeroes and overflow produce missing.",
    "decimal_format": "Format a uint as canonical decimal text without floating-point rounding.",
    "text_concat": "Join two text values within string/work bounds.",
    "media_type": "Parse a content-type text or byte value and return the lower-case media type without parameters, or missing for invalid syntax.",
    "destination": "Classify the exact locking script into the installed destination representation. Returns kind, destination and supported; unsupported scripts are explicit.",
    "payment_destination": "Use the installed payment-address script classification. Its supported interpretation differs from general destination classification; do not substitute public keys or other encodings.",
    "retains": "Apply the installed Bitcoin output-retention rule for the given height and exact script. It is a protocol fact helper, not a user setting.",
    "bip30_exception": "Check the installed mainnet BIP30 exception rule using exact height, block hash and coinbase status. A height alone is not enough.",
    "list_length": "Return the number of items in a list.",
    "list_at": "Read an item at a zero-based index. Check the result for missing when the index may be outside the list. Returns the selected list item's typed value or missing for an out-of-range index. Its fields are input-defined.",
    "list_contains": "Test whether the list contains a supported exact scalar value. It is not arbitrary recursive object equality.",
    "range_empty": "Create an empty ordered list of sat intervals.",
    "range_subsidy": "Construct the ordinal sat interval issued by the Bitcoin block subsidy at a height. This alone does not assign current ownership.",
    "range_concat": "Append one ordered range list to another. Order matters for FIFO assignment; this is not a sorted-set union.",
    "range_split": "Take the first value sats from an ordered range list and return an object with taken and rest ranges. An amount beyond the available ranges fails.",
    "range_value": "Sum the lengths of the ordered intervals with checked bounds.",
    "range_at": "Find the sat ordinal at an offset in the ordered interval sequence. An offset beyond the sequence produces missing."
  },
  "sourceDescriptions": {
    "bitcoin.transaction": "One scalar event for each transaction in a verified source block. Use its identity, block and coordinate fields for simple sparse rows.",
    "bitcoin.reveal": "Verified inscription reveal facts from a complete source unit. Sparse scalar expressions and ordered reveal-table state expose different field contracts.",
    "bitcoin.ordered": "Typed ordered Bitcoin events for transaction, input and output calculations. Guard kind before accessing event-specific fields.",
    "bitcoin.events": "Generic verified Bitcoin event input for typed sparse or custom-state programs. Protocol behavior must be built from the actual available primitives.",
    "bitcoin.header": "A verified block-header event. Suitable for header projections; no transaction body is supplied by a header.",
    "bitcoin.block": "A verified whole-block event for declared projections of block facts.",
    "bitcoin.block_body": "A verified raw block-body event, with raw bytes and declared size/hash facts.",
    "dependency.utxo": "A projection source supplied by a pinned supported UTXO snapshot/delta dependency, not arbitrary direct blockchain input.",
    "bitcoin.fifo": "Ordered Sat FIFO events with required genesis-prefix state and ordinary-transaction/coinbase handling. Use the fixed Sat contract."
  },
  "sourceFields": {
    "ref": "Stable source-coordinate reference appropriate to this source event. Use the current source's declared type and meaning; it is not automatically a transaction hash or inscription ID.",
    "txid": "Transaction ID text identifying the transaction under the current verified source contract.",
    "block_hash": "Hash text of the source Bitcoin block.",
    "block": "Block hash text in typed event contracts.",
    "height": "Source block height. Scalar sources expose an integer; typed sources expose uint. It is not a count of saved blocks.",
    "tx_index": "Zero-based transaction position within the source block.",
    "tx_ref": "Transaction source-coordinate reference, distinct from txid.",
    "reveal_index": "Reveal/envelope position within the current transaction's verified occurrence inventory.",
    "record": "The source's structured reveal record. Use documented members and status; it is not an arbitrary local database row.",
    "content_type": "Declared inscription content type: text in the scalar reveal contract, exact own-envelope bytes in ordered reveal tables. It can include parameters; exact equality does not remove them.",
    "has_content_type": "Whether a content-type field was actually present.",
    "body_hex": "Inscription body bytes represented as hexadecimal text. This is not automatically decoded text.",
    "has_body": "Whether an inscription body was present, independently of whether its length is zero.",
    "incomplete_fields": "The inscription envelope reports incomplete field pairs. Treat this as evidence, not a repaired field set.",
    "duplicate_fields": "The inscription envelope contains duplicate field occurrences. Do not silently assume one winner.",
    "payload_hex": "The declared payload chunks as hex text values in an array.",
    "metadata_hex": "Optional inscription metadata CBOR bytes represented as hex text. Decode with the compatible declared CBOR operation and inspect status.",
    "properties_hex": "Optional raw Ord property bytes represented as hex text. This is distinct from the interpreted properties object.",
    "metaprotocol": "Optional decoded metaprotocol text where the source can provide it.",
    "metaprotocol_hex": "Raw metaprotocol bytes as hex text; retains byte evidence separately from decoded text.",
    "metaprotocol_invalid_utf8": "Indicates invalid UTF-8 in the metaprotocol field rather than silently replacing bytes.",
    "properties": "Interpreted Ord properties with explicit status and optional decoded attributes/gallery.",
    "properties.status": "Whether properties were available and successfully decoded according to the source contract.",
    "properties.diagnostic": "Optional explanation for an unavailable or invalid properties result.",
    "properties.attributes": "Optional decoded attributes object.",
    "properties.attributes.title": "Optional decoded title text.",
    "properties.attributes.traits": "Decoded trait mapping. A dynamic tail selects one trait name; allowed scalar kinds and optional status remain significant.",
    "properties.attributes.ordered_traits": "The decoded ordered trait entries, preserving their declared order.",
    "properties.gallery": "Optional decoded gallery entries. Their presence does not establish ownership or external content availability.",
    "kind": "Event discriminator. Test it before reading fields specific to input, output, transaction, block, inscription or projection events.",
    "coinbase": "Whether the current transaction is coinbase. Available only in the relevant event context.",
    "prev_txid": "Transaction ID of a previous output spent by the current input.",
    "prev_vout": "Output index of the previous output spent by the current input.",
    "vout": "Zero-based output index in the current transaction.",
    "value": "Exact output or event amount in the unit declared by the source contract. A source amount does not establish unspent status.",
    "script": "Exact script bytes supplied by the current typed source event. Use appropriate parsing or classification helpers.",
    "input_index": "Zero-based input position within the current transaction.",
    "input_count": "Number of transaction inputs.",
    "output_count": "Number of transaction outputs.",
    "script_sig": "Current input's scriptSig bytes.",
    "sequence": "Current input sequence value.",
    "witness": "Current input witness data in the source's declared typed representation.",
    "wtxid": "Witness transaction ID supplied by the verified Bitcoin event source.",
    "version": "Decoded transaction or block version in the source context. Check the source/event before interpreting it.",
    "version_bits": "Raw version bit representation exposed by the source contract.",
    "lock_time": "Transaction lock-time value; it is not a statement that all spending conditions are satisfied.",
    "segwit": "Whether the transaction uses the source's SegWit serialization form.",
    "stripped_bytes": "Serialized transaction size excluding witness data.",
    "serialized_bytes": "Total serialized byte size for the object provided by this source.",
    "weight": "Transaction or block weight under the source's declared calculation.",
    "previous_block": "Previous block hash from the verified header/block.",
    "merkle_root": "Merkle-root value from the source header.",
    "time": "Header timestamp value, not the wall-clock time when Gateway processed it.",
    "bits": "Header compact difficulty-target encoding.",
    "nonce": "The Bitcoin header's unsigned 32-bit nonce field. It participates in the hashed proof-of-work header; it is not a unique block identifier or a count of work performed.",
    "transaction_count": "Number of transactions in the verified block.",
    "raw_header": "Exact header bytes supplied by the source.",
    "raw_block": "Exact serialized block bytes supplied by the source.",
    "body_sha256": "SHA-256 identity of the supplied block-body bytes under the raw-body contract.",
    "add": "Projection delta indicator identifying an addition versus removal under the pinned dependency contract.",
    "fact_page": "Pinned retained output-fact page coordinate used by the supported projection/state contract.",
    "fact_row": "Pinned row coordinate within a retained output-fact page.",
    "id": "Inscription identity on the applicable FIFO inscription event. It is unavailable on unrelated events.",
    "unbound": "Whether the FIFO inscription event is unbound under its installed placement contract.",
    "has_pointer": "Whether the inscription event includes a pointer.",
    "pointer": "Explicit inscription pointer value, meaningful only with its presence/status and event contract.",
    "input_value": "Resolved amount of the applicable FIFO input.",
    "input_offset": "Offset supplied for the relevant inscription/input context by the FIFO source contract.",
    "input_ref": "Input source-coordinate reference.",
    "outputs_value": "Total output amount supplied for the current FIFO transaction context.",
    "bitcoin.transaction.ref": "Transaction source-coordinate reference in the selected block; txid is a separate field.",
    "bitcoin.reveal.ref": "Verified inscription reveal-coordinate reference. This is not a conventional inscription ID or global inscription number.",
    "bitcoin.ordered.ref": "Typed event/output source-coordinate reference where the selected event provides it.",
    "bitcoin.reveal.record": "Structured current reveal record supplied by this source. Only catalogue-admitted field paths may be selected; object presence does not authorize arbitrary nested paths.",
    "bitcoin.header.version": "Version value decoded from the source Bitcoin block header.",
    "bitcoin.block.version": "Version value decoded from this block's header.",
    "bitcoin.events.version": "Version value of the current transaction event, when present under this event contract.",
    "bitcoin.fifo.id": "Identity supplied by the FIFO inscription event contract. It must not be read on unrelated transaction/output events.",
    "dependency.utxo.value": "Amount on the supported UTXO projection fact; interpret it together with the add/remove delta and pinned snapshot contract.",
    "parents": "Typed reveal-table list of declared parent inscription IDs from the own-envelope inventory. A declaration alone is not proof of parent authority.",
    "parent_count": "Number of declared parent entries on the typed reveal event.",
    "content_hash": "Content SHA-256 recorded by the verified reveal occurrence.",
    "body": "Exact own-envelope body bytes in the typed reveal-table contract; no delegate resolution or guessed text decoding.",
    "bitcoin.reveal · ordered · tables.cow.v1.content_type": "Exact own-envelope content-type bytes in the ordered reveal-table contract. The scalar reveal source uses text instead.",
    "bitcoin.reveal · ordered · tables.cow.v1.height": "Block height supplied as typed uint for an ordered reveal-table event.",
    "bitcoin.reveal.content_type": "Declared inscription content-type text in this scalar reveal source. It may include parameters, so exact text/plain equality does not match text/plain;charset=utf-8. The ordered reveal-table contract exposes exact own-envelope bytes instead."
  },
  "argumentDescriptions": {
    "left": "First operand. Its meaning depends on the named operation; type compatibility is checked.",
    "right": "Second operand, in order after left. Subtraction and concatenation are order-sensitive.",
    "value": "The value to inspect, convert, compare or consume. Use the displayed accepted types.",
    "dependency": "The exact local alias of a declared pinned dependency, not a network address.",
    "key": "Exact key or member name for this function. It is not automatically a source field.",
    "hex": "Hexadecimal text representing bytes; it is not base64 or plain decoded text.",
    "index": "Zero-based array/list position. Check bounds or presence where the result can be absent.",
    "entries": "The declared grouped entries collection; use the supported builder representation.",
    "allow_trailing": "Boolean allowing or rejecting bytes after the decoded CBOR item.",
    "max_output": "Maximum permitted decoded output size, still subject to interpreter limits.",
    "width": "Requested byte width for little-endian integer encoding.",
    "byte": "One byte value supplied as uint, within the function's accepted range.",
    "object": "Input typed object whose named member is being accessed or replaced.",
    "script": "Exact script bytes to parse or classify. Parsing is not script execution.",
    "offset": "Zero-based byte position or sat-sequence position according to the function.",
    "values": "Input typed list.",
    "txid": "Transaction ID text used to construct an outpoint key.",
    "vout": "Zero-based output index within the transaction.",
    "height": "Nonnegative Bitcoin block height within the source/coordinate bounds.",
    "tx_index": "Zero-based transaction position within that block.",
    "vin": "Zero-based transaction input index.",
    "envelope_index": "Zero-based reveal/envelope index used by the coordinate function.",
    "start": "Inclusive beginning offset.",
    "end": "Exclusive ending offset.",
    "needle": "Exact subsequence or scalar item to find.",
    "canonical_decimal": "ASCII bytes spelling an unsigned decimal without signs or noncanonical leading zeroes.",
    "content_type": "Text or bytes containing a media-type declaration, optionally with parameters.",
    "block": "Exact block hash text for the height-sensitive protocol check.",
    "coinbase": "Boolean identifying whether this is the coinbase transaction.",
    "ranges": "Ordered list of sat intervals with inclusive start and exclusive end. Order is part of FIFO meaning."
  },
  "nodeDescriptions": {
    "source": "Input source and contract declaration; its entry starts execution.",
    "outputs": "Simple-flow output-event filter.",
    "project": "Simple-flow selection of fields carried to later nodes.",
    "retain": "Simple-flow retained output with a table/key and enabled choice.",
    "step": "Executable operation on the control path.",
    "field": "Read a declared event field.",
    "literal": "Fixed scalar or typed value.",
    "variable": "Read a bound name from the current valid scope.",
    "call": "Evaluate a declared function with ordered arguments.",
    "object": "Construct named members from value inputs.",
    "table": "Declare an enabled table and its key/conflict rule.",
    "sink": "Declare a specifically supported native output.",
    "dependency": "Declare a pinned parent export/checkpoint.",
    "lookup": "Declare a pinned installed read-only point provider.",
    "export": "Declare an output contract offered to a dependent recipe."
  },
  "portDescriptions": {
    "entry": "Source execution start.",
    "next": "Next operation in this sequence.",
    "body": "Nested loop or true-branch sequence.",
    "else": "Alternate branch sequence where supported.",
    "in": "Incoming execution connection.",
    "value": "Output of an expression node.",
    "expr": "Main expression input of an operation.",
    "key": "Key expression input.",
    "table": "Declared table or binding reference.",
    "declare": "Registers this declaration with the source.",
    "arg:N": "Function argument at zero-based position N.",
    "member:name": "Object member input named by name.",
    "kind:name": "Source declaration slot, for example table:outputs or dependency:parent.",
    "input": "Simple-flow incoming event/row stream.",
    "output": "Simple-flow outgoing event/row stream."
  },
  "resultDescriptions": {
    "bytes_arc4": {
      "state": "value means the byte transformation completed. An invalid key length yields invalid.",
      "bytes": "Transformed payload bytes. Successful transformation does not authenticate a carrier or its key."
    },
    "json_item": {
      "state": "value indicates a successful parse. invalid means the payload failed the parser policy.",
      "kind": "The parsed JSON kind identifies an object, array, string, number, boolean (bool), or null.",
      "text": "Decoded string contents when the JSON kind is string.",
      "number": "Original number token including its sign, fractional digits and exponent spelling.",
      "bool": "Boolean value when the JSON kind is bool. Check kind before interpreting false.",
      "raw": "Original bytes of the selected JSON token or container.",
      "rest": "Remaining input after the decoded value, under the selected trailing-data policy.",
      "items": "Array elements as encoded JSON bytes in their original order.",
      "pairs": "Object entries in their original order. Each entry retains the decoded key, original key encoding and encoded value, including duplicate names."
    },
    "json_pair": {
      "key": "The decoded JSON property name of this entry.",
      "key_raw": "Original JSON string token for the property name, including its quotes and escape spelling.",
      "value": "Original encoded JSON value for this particular entry. Decode it with json_item."
    },
    "leb128_u128": {
      "state": "value means the integer completed within the unsigned 128-bit range. Check state first.",
      "reason": "On invalid input, distinguishes offset, termination, length and overflow errors.",
      "lo": "Least significant 64 bits of the decoded unsigned integer.",
      "hi": "Most significant 64 bits of the decoded unsigned integer.",
      "decimal": "Exact decimal digits of the full 128-bit unsigned value.",
      "consumed": "Number of encoded bytes consumed by a successful decode.",
      "next": "Exclusive byte offset following a successful decode. Use it for the next integer."
    },
    "cbor_item": {
      "state": "value means one CBOR item was decoded under allow_trailing; invalid means parse/trailing-byte rejection. Check this before using other members.",
      "kind": "Decoded CBOR kind: unsigned, negative, bytes, text, array, map, tag, bool, null, undefined, float or simple. Empty when state is invalid.",
      "uint": "CBOR unsigned argument. For negative integers the mathematical value is -1 minus this argument; for a tag this is the tag number. Interpret it with kind.",
      "bytes": "Byte-string payload when kind is bytes; otherwise its default empty byte value.",
      "text": "Text payload when kind is text; otherwise its default empty string.",
      "bool": "Boolean payload when kind is bool; otherwise false. Check kind rather than treating false as proof of a boolean.",
      "indefinite": "Whether the original decoded item used indefinite-length encoding.",
      "raw": "Original complete encoded bytes for the decoded item, preserving its actual CBOR representation.",
      "rest": "Unconsumed bytes after the first item. Nonempty rest is permitted only when allow_trailing was true.",
      "items": "For an array, a list of each child's original CBOR bytes. Decode a child with cbor_item to inspect it; children are not silently projected.",
      "pairs": "For a map, an ordered list of {key,value} objects. Both members are original CBOR bytes, preserving duplicate and non-text keys.",
      "tag": "Original encoded bytes of tagged content, when kind is tag. The tag number is the uint member; this field is its child, not its number.",
      "float_bits": "Exact floating-point payload bits as uint. Read with float_width; do not assume these bits are an exact integer value of the float.",
      "float_width": "Original float encoding width, 16, 32 or 64 when kind is float; otherwise zero.",
      "simple": "CBOR simple-value argument when relevant. Its existence does not make the value JSON-compatible."
    },
    "script_token_at": {
      "state": "token for a parsed token, end at the exact script end, out_of_range beyond it, or malformed for incomplete push data/encoding. Check state before consuming data.",
      "offset": "Zero-based byte offset at which this token read began.",
      "end": "Exclusive byte offset after a valid token. On unsuccessful reads it must not be used as a guessed next position.",
      "opcode": "Unsigned opcode byte. Parsing an opcode does not execute or validate Bitcoin spending conditions.",
      "push": "Whether the opcode uses the parser's data-push form. It does not imply the script is a valid inscription envelope.",
      "data": "Pushed payload bytes for a valid push token; otherwise empty bytes under the returned state."
    },
    "script_tokens": {
      "complete": "Whether the full script was tokenized without a malformed suffix. This is syntax completeness, not script execution success.",
      "error_offset": "Current scan position when scanning stopped; read with complete. At successful completion it reaches the script end.",
      "tokens": "List of token objects with the script_token_at member shape. This helper materializes the list and is bounded."
    },
    "bytes_brotli": {
      "state": "value for successful bounded decoding, limit when decoded output exceeds max_output, or invalid for a decode/close error. Interpreter budget or cancellation errors still fail the operation.",
      "bytes": "Decoded bytes only when state is value; empty when state is limit or invalid. Empty data alone cannot distinguish successful empty output from failure."
    },
    "range_split": {
      "taken": "The first requested number of sats, preserved as an ordered range sequence.",
      "rest": "The remaining ordered ranges. Splitting beyond the available total is an error, not an empty remainder."
    },
    "destination": {
      "kind": "Installed classification of the exact locking script. Interpret together with supported.",
      "destination": "Installed canonical destination text when supported; empty otherwise. Do not substitute a different public-key/address encoding.",
      "supported": "Whether this exact script has a supported destination representation. It is not proof that the output is unspent."
    },
    "payment_destination": {
      "kind": "Installed payment-script classification for the exact bytes.",
      "destination": "Supported payment-address text, or empty when this classifier has no representation.",
      "supported": "Whether the payment classifier produced a destination. This differs from arbitrary address guessing and does not imply a balance."
    },
    "for_each": {
      "index": "Zero-based index of the current list item, exposed as uint within the loop binding.",
      "value": "The current typed list item, retaining its own kind and fields. The item's internal object members are defined by the input list, not globally."
    },
    "for_script_tokens": {
      "index": "Zero-based token ordinal in the binding supplied to body, or the malformed token position supplied to else.",
      "value": "Token object with state, offset, end, opcode, push and data, using the script_token_at shape. The full script is checked first: a malformed suffix runs else without executing any body instructions."
    },
    "cbor_map_pair": {
      "key": "Original encoded CBOR bytes of this map key. It may be non-text or duplicate another key.",
      "value": "Original encoded CBOR bytes of this map value. Decode it explicitly to inspect its kind and members."
    },
    "groups_builder_entry": {
      "key": "Unique text group key in the groups-builder's frozen ordered list.",
      "value": "List of values accumulated for this key in the builder. grouped_find returns this list, or missing when the key is absent."
    }
  },
  "resultTypes": {
    "bytes_arc4": {
      "state": "text",
      "bytes": "bytes"
    },
    "json_item": {
      "state": "text",
      "kind": "text",
      "text": "text",
      "number": "text",
      "bool": "bool",
      "raw": "bytes",
      "rest": "bytes",
      "items": "list of bytes",
      "pairs": "list of json_pair objects"
    },
    "json_pair": {
      "key": "text",
      "key_raw": "bytes",
      "value": "bytes"
    },
    "leb128_u128": {
      "state": "text",
      "reason": "text",
      "lo": "uint",
      "hi": "uint",
      "decimal": "text",
      "consumed": "uint",
      "next": "uint"
    },
    "cbor_item": {
      "state": "text",
      "kind": "text",
      "uint": "uint",
      "bytes": "bytes",
      "text": "text",
      "bool": "bool",
      "indefinite": "bool",
      "raw": "bytes",
      "rest": "bytes",
      "items": "list of bytes",
      "pairs": "list of cbor_map_pair objects",
      "tag": "bytes",
      "float_bits": "uint",
      "float_width": "uint",
      "simple": "uint"
    },
    "script_token_at": {
      "state": "text",
      "offset": "uint",
      "end": "uint",
      "opcode": "uint",
      "push": "bool",
      "data": "bytes"
    },
    "script_tokens": {
      "complete": "bool",
      "error_offset": "uint",
      "tokens": "list of script_token_at objects"
    },
    "bytes_brotli": {
      "state": "text",
      "bytes": "bytes"
    },
    "range_split": {
      "taken": "ranges",
      "rest": "ranges"
    },
    "destination": {
      "kind": "text",
      "destination": "text",
      "supported": "bool"
    },
    "payment_destination": {
      "kind": "text",
      "destination": "text",
      "supported": "bool"
    },
    "for_each": {
      "index": "uint",
      "value": "any typed value"
    },
    "for_script_tokens": {
      "index": "uint",
      "value": "script_token_at object"
    },
    "cbor_map_pair": {
      "key": "bytes",
      "value": "bytes"
    },
    "groups_builder_entry": {
      "key": "text",
      "value": "list"
    }
  },
  "resultPolicies": {
    "object_set": "Input-defined object shape: returns the supplied object's members with the requested key set to the supplied value. Member names and nested values are defined by your recipe; there is no global fixed result schema.",
    "list_append": "Input-defined list items: preserves the input items and appends the supplied typed value. Items may have different kinds; inspect each declared kind before use.",
    "list_concat": "Input-defined list items: joins left and right in order without inventing an object-member schema.",
    "grouped_find": "Returns the matched groups entry's value list, whose items are defined by the values you accumulated; returns missing for an absent key. The frozen entry wrapper is documented as groups_builder_entry.",
    "get": "Returns exactly the required object member's typed value. Its nested fields are defined by the input object; a missing required member is an error.",
    "object_find": "Returns the optional object member's typed value or missing. Nested fields are input-defined.",
    "list_at": "Returns the selected list item's typed value or missing for an out-of-range index. Its fields are input-defined."
  },
  "glossary": {
    "Recipe": "Instructions that turn declared source facts into saved rows or state.",
    "Index": "A saved set of results with its own identity and evaluated coverage.",
    "Draft": "The current unsaved editor document; it is not automatically the recipe of a selected index.",
    "Source": "The declared input that supplies events and fields.",
    "Event": "One item of source information, such as a transaction, output or reveal.",
    "Field": "A fact available on an event under its source contract.",
    "Expression": "A literal, field, variable, function call or object construction that produces a value.",
    "Operation": "An instruction executed on the program's control path.",
    "Table": "A named output or state collection.",
    "Key": "The identifier used to distinguish one table entry.",
    "Variable": "A temporary named value bound by the program.",
    "Storage contract": "The exact supported shape and persistence rules for a recipe's result/state.",
    "Sparse": "Independent evaluated source units; coverage can have gaps.",
    "Ordered prefix": "An unbroken evaluated sequence needed by stateful contracts.",
    "Origin": "The minimum source block allowed by the definition.",
    "Dependency": "Pinned evidence from another saved or built-in result.",
    "Lookup": "A read-only installed point provider with an exact binding.",
    "Export": "A declared result another recipe may consume under a supported contract.",
    "Coverage": "Evidence identifying which source units have actually been evaluated.",
    "Checkpoint": "A checked saved state bound to its chain/source point.",
    "Semantic fingerprint": "Hash identifying program behavior and interpreter rules.",
    "Revision": "Identity binding executable semantics and the exact saved document.",
    "JSON SHA-256": "Hash of exact UTF-8 document bytes.",
    "Metadata": "Document data carried alongside an inscription; it does not itself execute.",
    "CBOR": "A binary typed document encoding that can represent more values than JSON.",
    "Opaque": "A preserved CBOR value that the JSON document cannot represent.",
    "Port": "A named input or output on a node.",
    "Wire": "A graph relationship between two exact ports.",
    "Validation": "Current compiler acceptance of the definition, not execution or proof of intended meaning."
  },
  "limitDescriptions": {
    "public_document_bytes": "Maximum UTF-8 bytes in the complete public namespaced source document, including unrelated namespaces.",
    "internal_compiler_document_bytes": "Maximum internal executable definition size used by compiler parsing; distinct from complete public source size.",
    "registry_compiled_admission_bytes": "Maximum compiled/admitted registry program size. A larger formatted source document can still fail this smaller executable bound.",
    "recipe_body_json_depth": "Maximum JSON nesting in the executable recipe body.",
    "document_json_depth": "Maximum JSON nesting in the complete namespaced document.",
    "scalar_steps": "Maximum number of scalar instructions in the allowed sequence.",
    "tables": "Maximum declared table count.",
    "scalar_row_columns": "Maximum number of columns in a scalar emitted row.",
    "scalar_expression_work": "Expression work bound for scalar evaluation.",
    "scalar_integer_digits": "Maximum digits in a scalar integer literal; not the CBOR metadata numeric bound.",
    "scalar_decoded_bytes": "Maximum decoded byte value under scalar evaluation.",
    "scalar_event_output_bytes": "Maximum scalar output bytes per event.",
    "ordered_steps_per_scope": "Maximum sequential instructions within one typed control scope.",
    "ordered_instructions_total": "Maximum total typed instructions across nested scopes.",
    "ordered_depth": "Maximum typed control/expression nesting depth.",
    "ordered_range_iterations": "Maximum bounded for_range iteration count.",
    "ordered_materialized_events": "Bound on materialized event batches in the relevant typed execution path; streaming has separate accounting.",
    "ordered_work": "Work-accounting limit for existing bounded typed evaluation.",
    "state_hard_touched_keys": "Hard bound on distinct state keys touched within a state transaction.",
    "state_hard_operations": "Hard bound on state operations in a state transaction.",
    "state_hard_value_bytes": "Hard bound for one state value's encoded bytes.",
    "state_hard_bytes": "Hard bound on charged state bytes in a state transaction.",
    "state_table_name_bytes": "Maximum bytes in a state table name.",
    "state_key_bytes": "Maximum bytes in a state key under the state contract; sparse outputs can have separate rules.",
    "flow_coordinate_abs_max": "Maximum absolute signed whole-pixel node coordinate. It protects serialization/browser precision; negative coordinates are allowed.",
    "streaming_profile": "Exact public profile identifier enabling streaming collections and tokens.",
    "streaming_work_per_source_unit": "Streaming work-accounting limit per source unit; not unlimited host CPU or memory.",
    "streaming_live_builders": "Maximum simultaneously live streaming builders.",
    "streaming_items": "Maximum collection item count under streaming accounting.",
    "streaming_byte_value_bytes": "Maximum bytes in a streaming byte value.",
    "streaming_owned_bytes": "Maximum currently owned streaming value memory accounted by the interpreter.",
    "streaming_charged_allocation_bytes": "Maximum cumulative charged streaming allocations; distinct from currently live/owned bytes."
  }
};
});
