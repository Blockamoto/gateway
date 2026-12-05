"use strict";

const byId = id => document.getElementById(id);
const recipe = byId("recipe");
const indexRecipePath = "/api/v1/index/recipes/text";
const registeredRecipePath = indexRecipePath + "/registered";
const trackRecipePath = "/api/v1/index/recipe-tracks";
let draft = { registered: null };
let registering = false;
let pickerRequest = 0;
let detailRequest = 0;
const pageSize = 25;
const numberFormat = new Intl.NumberFormat("en");
const formatCount = count => numberFormat.format(count);
const state = {
  mode: "single",
  catalog: { blocks: [], producers: [] },
  catalogStatus: "loading",
  catalogRequest: 0,
  needsDefaultHeight: true,
  revision: 0,
  busy: false,
  run: null,
  runRevision: 0,
  offset: 0,
  view: "rows",
  paging: false,
  saveTarget: null,
};

function element(tag, className, content) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (content !== undefined) node.textContent = content;
  return node;
}

function feedback(id, message = "", tone = "info") {
  const box = byId(id);
  box.dataset.tone = tone;
  box.textContent = message;
  box.hidden = !message;
}

async function api(path, data) {
  const options = data === undefined ? {} : {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(data),
  };
  const response = await fetch(path, { ...options, cache: "no-store" });
  let body;
  try {
    // Preserve decimal wire values that would otherwise round in a browser number.
    body = JSON.parse(await response.text(), (key, value, context) =>
      typeof value === "number" && Number.isInteger(value) && !Number.isSafeInteger(value) && context?.source
        ? context.source : value);
  } catch {
    throw new Error("The local server returned an unreadable response (HTTP " + response.status + ").");
  }
  if (!response.ok || body?.error) {
    const error = new Error(body?.error || "The request failed (HTTP " + response.status + ").");
    error.canFetch = body?.can_fetch === true;
    throw error;
  }
  return body;
}

function savedDirective() {
  const first = recipe.value.trimStart().split("\n", 1)[0].trim();
  return /^saved(?:\s|$)/.test(first) ? first.slice(5).trim() : null;
}

function indexRecipeID(source = recipe.value) {
  const first = source.split("\n").map(line => line.trim())
    .find(line => line && !line.startsWith("#") && !line.startsWith("//"));
  return /^recipe\s+(.+)$/.exec(first || "")?.[1]?.trim() || "";
}

function editingRegisteredRecipe(id) {
  const entry = draft.registered;
  return entry && (id === entry.id || id === indexRecipeID(entry.recipe));
}

const isIndexRecipe = () => Boolean(indexRecipeID());

function sourceMode(native) {
  return native && !["single", "range"].includes(state.mode) ? "range" : state.mode;
}

function updateScope() {
  const id = savedDirective();
  const nativeID = indexRecipeID();
  const native = Boolean(nativeID);
  const mode = sourceMode(native);
  const save = byId("register-index-recipe");
  save.disabled = registering || !recipe.value.trim();
  const add = byId("add-saved-track");
  add.hidden = parent === window || draft.registered?.path !== trackRecipePath || draft.registered.recipe !== recipe.value;
  add.disabled = registering;
  byId("save-and-add-track").hidden = parent === window;
  save.textContent = editingRegisteredRecipe(nativeID) || (!native && draft.registered?.path === trackRecipePath)
    ? "Save changes" : "Save recipe";
  if (native) save.removeAttribute("aria-haspopup");
  else save.setAttribute("aria-haspopup", "dialog");
  byId("index-scope-hint").hidden = !native;
  byId("node-catalog").hidden = native;
  byId("block-range-hint").hidden = native;
  byId("block-scope").hidden = id !== null;
  byId("saved-scope").hidden = id === null;
  if (id !== null) {
    const producer = state.catalog.producers.find(item => item.id === id);
    byId("saved-source-name").textContent = producer?.name || "Inherited scope";
    byId("saved-source-id").textContent = id || "Enter the saved result ID on the first line.";
  }
  document.querySelectorAll("[data-mode]").forEach(button => {
    button.hidden = native && !["single", "range"].includes(button.dataset.mode);
    button.setAttribute("aria-pressed", button.dataset.mode === mode);
  });
  document.querySelectorAll("[data-fields]").forEach(group => {
    group.hidden = group.dataset.fields !== mode;
  });
}

function updateCursor() {
  const before = recipe.value.slice(0, recipe.selectionStart);
  const line = before.split("\n").length;
  const column = before.length - before.lastIndexOf("\n");
  byId("cursor").textContent = "Ln " + line + ", Col " + column;
}

function updateLineNumbers() {
  const lines = recipe.value.split("\n").length;
  byId("line-numbers").textContent = Array.from({ length: lines }, (_, index) => index + 1).join("\n");
  byId("line-numbers").scrollTop = recipe.scrollTop;
}

function changed() {
  state.revision++;
  feedback("editor-feedback");
  if (state.run) renderFooter();
}

function updateCode() {
  changed();
  feedback("registration-feedback");
  updateScope();
  updateLineNumbers();
  updateCursor();
}

function parseHeight(value, label) {
  const text = value.trim();
  if (!/^\d+$/.test(text) || !Number.isSafeInteger(Number(text))) {
    throw new Error("Enter a whole, nonnegative " + label + ".");
  }
  return Number(text);
}

function getSource() {
  if (savedDirective() !== null) return { mode: "saved" };
  const mode = sourceMode(isIndexRecipe());
  if (mode === "single") return { mode, height: parseHeight(byId("height").value, "block height") };
  if (mode === "range") {
    const start = parseHeight(byId("range-start").value, "first height");
    const end = parseHeight(byId("range-end").value, "last height");
    if (end < start) throw new Error("The last height must be at least the first height.");
    return { mode, start, end };
  }
  if (mode === "list") {
    const parts = byId("heights").value.trim().split(/[\s,]+/).filter(Boolean);
    if (!parts.length) throw new Error("Enter at least one height in the list.");
    return { mode, heights: parts.map(value => parseHeight(value, "block height in the list")) };
  }
  const hex = byId("block-hex").value.replace(/\s/g, "");
  if (!hex.length || hex.length % 2 || /[^0-9a-f]/i.test(hex)) {
    throw new Error("Paste a complete raw block as pairs of hexadecimal digits.");
  }
  return { mode, hex };
}

function renderCatalog() {
  const { blocks, producers, node } = state.catalog;
  byId("source-node").hidden = !node;
  if (node) {
    const selected = node.height >= 0 ? "Selected header " + formatCount(node.height) : "Headers unavailable";
    byId("source-node").textContent = selected + " · " + (node.headers_status || "status unknown") +
      " · " + formatCount(node.peers || 0) + " connected peers. " +
      (node.network_enabled === false ? "Peer acquisition is disabled." :
       "Run checks local bytes first, then requests missing blocks from Bitcoin peers.");
  }
  byId("library-count").textContent = formatCount(producers.length);
  byId("library-count").hidden = !producers.length;
  byId("catalog-summary").textContent = state.catalogStatus === "ready"
    ? (node ? "Recently verified blocks" : "Available local blocks") + " (" + formatCount(blocks.length) + ")"
    : state.catalogStatus === "error" ? "Local catalog unavailable" : "Loading local blocks…";
  byId("catalog-heights").replaceChildren(...blocks.map(block => {
    const option = element("option");
    option.value = block.height;
    return option;
  }));
  const list = byId("block-list");
  list.replaceChildren();
  if (!blocks.length) {
    const message = state.catalogStatus === "error"
      ? "The block catalog could not be loaded." : "No blocks are listed.";
    list.append(element("p", "hint", message));
  }
  for (const block of blocks) {
    const row = element("div", "block-option");
    const hash = element("code", "hash", block.hash);
    hash.title = block.hash || "";
    row.append(element("code", "", block.height), hash);
    list.append(row);
  }
  updateScope();
  renderLibrary();
}

async function refreshCatalog() {
  const request = ++state.catalogRequest;
  try {
    const catalog = await api("/api/catalog");
    if (request !== state.catalogRequest) return;
    state.catalog = { blocks: catalog.blocks || [], producers: catalog.producers || [], node: catalog.node };
    state.catalogStatus = "ready";
    if (state.needsDefaultHeight && state.catalog.blocks.length) {
      const block = state.catalog.blocks.find(item => Number(item.height) === 0) || state.catalog.blocks[0];
      byId("height").value = block.height;
      state.needsDefaultHeight = false;
    } else if (state.needsDefaultHeight && catalog.node && catalog.node.height >= 0) {
      byId("height").value = "0";
      state.needsDefaultHeight = false;
    }
  } catch (error) {
    if (request !== state.catalogRequest) return;
    state.catalogStatus = "error";
    feedback("library-feedback", error.message, "error");
  }
  renderCatalog();
}

const tutorialDialog = byId("tutorials");
let tutorialIndexPosition = 0;
let tutorialIndexButton = null;
let loadingTutorials = false;
let tutorials = null;

function showTutorialIndex() {
  byId("tutorial-index").hidden = false;
  byId("tutorial-detail").hidden = true;
  byId("tutorials-title").hidden = false;
  byId("tutorial-back").hidden = true;
  tutorialDialog.setAttribute("aria-labelledby", "tutorials-title");
}

function showTutorial(tutorial, button) {
  tutorialIndexPosition = tutorialDialog.scrollTop;
  tutorialIndexButton = button;
  const scope = tutorial.source;
  let scopeText = "Single · Block height " + scope.height;
  if (scope.mode === "range") scopeText = "Range · First height " + scope.start + ", last height " + scope.end;
  if (scope.mode === "list") scopeText = "List · Block heights " + scope.heights.join(", ");
  byId("tutorial-source").textContent = scopeText;
  for (const field of ["title", "catalog", "observation", "history", "concepts", "reference"]) {
    byId("tutorial-" + field).textContent = tutorial[field] || "";
  }
  byId("tutorial-concepts-section").hidden = !tutorial.concepts;
  byId("tutorial-code").textContent = tutorial.recipe;
  feedback("tutorial-copy-feedback");
  byId("tutorial-index").hidden = true;
  byId("tutorial-detail").hidden = false;
  byId("tutorials-title").hidden = true;
  byId("tutorial-back").hidden = false;
  tutorialDialog.setAttribute("aria-labelledby", "tutorial-title");
  byId("tutorial-title").focus({ preventScroll: true });
  tutorialDialog.scrollTop = 0;
}

function renderTutorialList() {
  const terms = byId("tutorial-query").value.toLowerCase().trim().split(/\s+/).filter(Boolean);
  const matches = tutorials.filter(tutorial => {
    const text = [tutorial.title, tutorial.catalog, tutorial.group, tutorial.recipe].join(" ").toLowerCase();
    return terms.every(term => text.includes(term));
  });
  const list = byId("tutorial-list");
  list.replaceChildren();
  const groups = new Map();
  for (const tutorial of matches) {
    const name = tutorial.group || "Recipe tutorials";
    if (!groups.has(name)) {
      const entries = element("ul", "tutorial-entries");
      list.append(element("h3", "tutorial-group", name), entries);
      groups.set(name, entries);
    }
    const item = element("li");
    const button = element("button", "tutorial-link", tutorial.title);
    const arrow = element("span", "", "›");
    arrow.setAttribute("aria-hidden", "true");
    button.append(arrow);
    button.addEventListener("click", () => showTutorial(tutorial, button));
    item.append(button);
    groups.get(name).append(item);
  }
  let message = tutorials.length ? "" : "No tutorials available.";
  if (terms.length) message = matches.length + (matches.length === 1 ? " tutorial matches." : " tutorials match.");
  feedback("tutorial-list-feedback", message);
}

async function openTutorials() {
  showTutorialIndex();
  tutorialDialog.showModal();
  tutorialDialog.scrollTop = 0;
  if (loadingTutorials || tutorials) return;
  loadingTutorials = true;
  feedback("tutorial-list-feedback", "Loading tutorials…");
  try {
    tutorials = (await api("/api/tutorials")).tutorials;
    byId("tutorial-search").hidden = !tutorials.length;
    renderTutorialList();
  } catch (error) {
    feedback("tutorial-list-feedback", error.message, "error");
  } finally {
    loadingTutorials = false;
  }
}

async function copyTutorialRecipe() {
  const code = byId("tutorial-code");
  const value = code.textContent;
  try {
    await navigator.clipboard.writeText(value);
    if (code.textContent === value) feedback("tutorial-copy-feedback", "Copied recipe.");
  } catch {
    if (!tutorialDialog.open || byId("tutorial-detail").hidden || code.textContent !== value) return;
    const selection = window.getSelection();
    const range = document.createRange();
    range.selectNodeContents(code);
    selection.removeAllRanges();
    selection.addRange(range);
    feedback("tutorial-copy-feedback", "Recipe selected. Use your device’s Copy command.");
  }
}

function renderLibrary() {
  const list = byId("producers");
  list.replaceChildren();
  if (!state.catalog.producers.length) {
    const message = state.catalogStatus === "error" ? "Saved test results could not be loaded."
      : state.catalogStatus === "loading" ? "Loading saved test results…" : "No saved test results yet.";
    list.append(element("p", "pane-note", message));
    return;
  }
  for (const producer of state.catalog.producers) {
    const item = element("article", "producer");
    item.append(element("h3", "", producer.name), element("p", "", producer.kind + " · " + formatCount(producer.count) + " rows"));
    item.append(element("code", "wrap-id", producer.id));
    const actions = element("div", "editor-actions");
    const use = element("button", "button outline small", "Use as source");
    use.addEventListener("click", () => useProducer(producer));
    const copy = element("button", "button outline small", "Copy ID");
    copy.addEventListener("click", async () => {
      try {
        await navigator.clipboard.writeText(producer.id);
        feedback("library-feedback", "Copied result ID.");
      } catch {
        feedback("library-feedback", "Select and copy the result ID shown above.");
      }
    });
    actions.append(use, copy);
    item.append(actions);
    list.append(item);
  }
}

function useProducer(producer) {
  const previous = recipe.value;
  const previousDraft = draft;
  draft = { registered: null };
  const directive = "saved " + producer.id;
  recipe.value = directive;
  byId("library").close();
  recipe.focus();
  recipe.setSelectionRange(recipe.value.length, recipe.value.length);
  updateCode();
  if (previous && previous !== directive) {
    feedback("editor-feedback", "Started a recipe from “" + producer.name + "”.");
    const undo = element("button", "undo", "Restore previous text");
    undo.addEventListener("click", () => {
      recipe.value = previous;
      draft = previousDraft;
      recipe.focus();
      updateCode();
    });
    byId("editor-feedback").append(undo);
  }
}

async function listIndexRecipes(registered, request) {
  const list = byId(registered ? "registered-recipe-list" : "index-recipe-list");
  const status = registered ? "registered-recipes-feedback" : "index-recipes-feedback";
  list.replaceChildren();
  feedback(status, "Loading recipes…");
  try {
    const paths = registered ? [trackRecipePath, registeredRecipePath] : [indexRecipePath];
    const results = await Promise.allSettled(paths.map(path => api(path)));
    if (request !== pickerRequest) return;
    const recipes = results.flatMap((result, index) => result.status === "fulfilled"
      ? result.value.recipes.map(entry => ({ ...entry, path: paths[index] })) : []);
    if (!recipes.length && results.every(result => result.status === "rejected")) throw results[0].reason;
    const archive = byId("archive-recipe-list");
    if (!registered) archive.replaceChildren();
    for (const entry of recipes) {
      const button = element("button", "button outline", entry.title);
      button.type = "button";
      if (registered) {
        button.append(element("span", "registered-recipe-id", entry.id));
        button.addEventListener("click", () => loadRegisteredRecipe(entry));
      } else {
        button.addEventListener("click", () => useIndexRecipe(entry, false));
      }
      button.dataset.search = (entry.title + " " + entry.id).toLowerCase();
      (entry.archived && !registered ? archive : list).append(button);
    }
    filterIndexRecipes();
    if (results.some(result => result.status === "rejected")) {
      feedback(status, "Some saved recipes could not be loaded.", "error");
    } else {
      feedback(status, recipes.length ? "" : registered ? "No saved recipes yet." : "No built-in recipes available.");
    }
  } catch (error) {
    if (request === pickerRequest) feedback(status, error.message, "error");
  }
}

function filterIndexRecipes() {
  const query = byId("find-index-recipe").value.trim().toLowerCase();
  const dialog = byId("index-recipes");
  for (const button of dialog.querySelectorAll("button[data-search]")) {
    button.hidden = !button.dataset.search.includes(query);
  }
  byId("recipe-archive").hidden = !byId("archive-recipe-list").querySelector("button:not([hidden])");
  byId("recipe-search-empty").hidden = !query || !!dialog.querySelector("button[data-search]:not([hidden])");
}
byId("find-index-recipe").addEventListener("input", filterIndexRecipes);

function openIndexRecipes() {
  const request = ++pickerRequest;
  ++detailRequest;
  byId("find-index-recipe").value = "";
  byId("recipe-archive").hidden = byId("recipe-search-empty").hidden = true;
  byId("archive-recipe-list").replaceChildren();
  byId("index-recipes").showModal();
  byId("find-index-recipe").focus();
  listIndexRecipes(false, request);
  listIndexRecipes(true, request);
}

async function loadRegisteredRecipe({ id, path }) {
  const request = ++detailRequest;
  feedback("registered-recipes-feedback", "Opening saved recipe…");
  try {
    const { entry } = await api(path + "?id=" + encodeURIComponent(id));
    if (request === detailRequest && byId("index-recipes").open) useIndexRecipe({ ...entry, path }, true);
  } catch (error) {
    if (request === detailRequest && byId("index-recipes").open) feedback("registered-recipes-feedback", error.message, "error");
  }
}

function stateOrigin(text) {
  const match = /^[ \t]*state[ \t]+from[ \t]+(\d+)[ \t]*$/mi.exec(text);
  return match ? parseHeight(match[1], "state start") : null;
}

function useIndexRecipe(entry, registered, testHeight) {
  const first = byId("range-start");
  const last = byId("range-end");
  const previous = { text: recipe.value, mode: state.mode, start: first.value, end: last.value, height: byId("height").value, draft };
  draft = { registered: registered ? entry : null };
  recipe.value = entry.recipe;
  const origin = stateOrigin(entry.recipe);
  if (origin !== null) {
    state.mode = "range";
    state.needsDefaultHeight = false;
    first.value = last.value = byId("height").value = String(origin);
  } else if (indexRecipeID(entry.recipe)) {
    state.mode = "range";
    first.value = entry.source?.start ?? 0;
    last.value = entry.source?.end ?? 1;
  } else if (Number.isSafeInteger(testHeight)) {
    state.mode = "single";
    state.needsDefaultHeight = false;
    byId("height").value = String(testHeight);
  }
  byId("index-recipes").close();
  updateCode();
  feedback("registration-feedback", registered ? entry.note : "");
  recipe.focus();
  recipe.setSelectionRange(0, 0);
  if (previous.text) {
    feedback("editor-feedback", "Opened " + entry.title + ".");
    const undo = element("button", "undo", "Restore previous draft");
    undo.addEventListener("click", () => {
      draft = previous.draft;
      recipe.value = previous.text;
      state.mode = previous.mode;
      byId("height").value = previous.height;
      first.value = previous.start;
      last.value = previous.end;
      updateCode();
      recipe.focus();
    });
    byId("editor-feedback").append(undo);
  }
}

async function registerIndexRecipe() {
  const id = indexRecipeID();
  if (registering || !recipe.value.trim()) return;
  if (!id) {
    const name = byId("recipe-name");
    name.value = draft.registered?.path === trackRecipePath ? draft.registered.title : "";
    feedback("save-recipe-feedback");
    byId("save-recipe-dialog").showModal();
    name.focus();
    return;
  }
  const target = draft;
  const body = { recipe: recipe.value };
  if (editingRegisteredRecipe(id)) {
    body.previous_revision = target.registered.revision;
    body.previous_semantic_hash = target.registered.semantic_hash;
  }
  registering = true;
  updateScope();
  feedback("registration-feedback", "Saving index recipe…");
  try {
    const { entry } = await api(registeredRecipePath, body);
    target.registered = { ...entry, path: registeredRecipePath };
    if (draft === target && indexRecipeID() === id) {
      const message = recipe.value === body.recipe ? entry.note || "" : "Your later edits are still in the editor.";
      feedback("registration-feedback", ("Saved " + entry.title + ". " + message).trim());
    }
  } catch (error) {
    if (draft === target && indexRecipeID() === id) feedback("registration-feedback", error.message, "error");
  } finally {
    registering = false;
    updateScope();
  }
}

async function addSavedTrack() {
  const target = draft, entry = target.registered;
  if (registering || parent === window || entry?.path !== trackRecipePath || entry.recipe !== recipe.value) return;
  registering = true;
  updateScope();
  feedback("registration-feedback", "Saved " + entry.title + ". Adding to the timeline…");
  const channel = new MessageChannel();
  let timer;
  try {
    const result = await new Promise((resolve, reject) => {
      timer = setTimeout(() => reject(new Error("Check the timeline before retrying.")), 30000);
      channel.port1.onmessage = event => resolve(event.data);
      parent.postMessage({ type: "gateway:add-recipe-track", id: entry.id, revision: entry.revision }, location.origin, [channel.port2]);
    });
    if (result.error) throw new Error(result.error);
    if (draft === target && recipe.value === entry.recipe) {
      feedback("registration-feedback", "Saved " + entry.title + ". " + (result.existing ? "Already on the timeline." : "Added to the timeline.") + " Indexing has not started.");
    }
  } catch (error) {
    if (draft === target && recipe.value === entry.recipe) feedback("registration-feedback", "Saved " + entry.title + ". Timeline placement failed. " + error.message, "error");
  } finally {
    clearTimeout(timer);
    channel.port1.close();
    registering = false;
    updateScope();
  }
}

async function saveTrackRecipe(event) {
  event.preventDefault();
  if (registering) return;
  const addTrack = event.submitter === byId("save-and-add-track");
  const title = byId("recipe-name").value.trim();
  if (!title) {
    feedback("save-recipe-feedback", "Enter a recipe name.", "error");
    return;
  }
  const target = draft;
  const previous = target.registered?.path === trackRecipePath ? target.registered : null;
  const body = { id: previous?.id ?? "recipe-" + crypto.randomUUID(), title, recipe: recipe.value };
  if (previous) body.previous_revision = previous.revision;
  registering = true;
  updateScope();
  byId("save-recipe-submit").disabled = byId("save-and-add-track").disabled = true;
  feedback("save-recipe-feedback", "Saving recipe…");
  try {
    const { entry } = await api(trackRecipePath, body);
    target.registered = { ...entry, path: trackRecipePath };
    byId("save-recipe-dialog").close();
    if (draft === target) feedback("registration-feedback", "Saved " + entry.title + "." + (recipe.value !== body.recipe ? " Your later edits are still in the editor." : ""));
    if (addTrack && draft === target && recipe.value === body.recipe) {
      registering = false;
      return await addSavedTrack();
    }
    if (parent !== window) parent.postMessage({ type: "gateway:index-recipe-saved" }, location.origin);
  } catch (error) {
    feedback("save-recipe-feedback", error.message, "error");
  } finally {
    registering = false;
    byId("save-recipe-submit").disabled = byId("save-and-add-track").disabled = false;
    updateScope();
  }
}

function textValue(value) {
  if (value === null) return "null";
  if (value === undefined) return "";
  return typeof value === "object" ? JSON.stringify(value) : String(value);
}

function treeLine(tag, label, description) {
  const line = element(tag, "tree-line");
  if (label) line.append(element("span", "tree-key", label), document.createTextNode(" "));
  line.append(document.createTextNode(description));
  return line;
}

function disclosure(className, label, description, contents) {
  const details = element("details", className);
  details.append(treeLine("summary", label, description));
  function expand() {
    if (!details.open) return;
    details.removeEventListener("toggle", expand);
    details.append(contents());
  }
  details.addEventListener("toggle", expand);
  return details;
}

// Build one sibling page on demand. Descendant disclosures keep their own state.
function childPages(count, readPage) {
  const branch = element("div", "tree-branch");
  const list = element("ul", "tree-list");
  const more = element("button", "tree-more");
  const status = element("div", "tree-status");
  status.setAttribute("role", "status");
  branch.append(list, more, status);
  let offset = 0;
  async function appendPage(focusNew) {
    more.disabled = true;
    more.hidden = offset === 0;
    status.textContent = "Loading…";
    const end = Math.min(offset + pageSize, count);
    try {
      const nodes = await readPage(offset, end);
      if (nodes.length !== end - offset) throw new Error("Incomplete page of result data.");
      const start = offset;
      for (const node of nodes) {
        const item = element("li");
        item.append(node);
        list.append(item);
      }
      offset = end;
      more.hidden = offset === count;
      more.textContent = "Show next " + formatCount(Math.min(pageSize, count - offset)) + " (" + formatCount(offset) + " of " + formatCount(count) + ")";
      status.textContent = "";
      if (focusNew && nodes.length) {
        const item = list.children[start];
        const target = item.querySelector(":scope > details > summary") || item;
        if (target === item) target.tabIndex = -1;
        target.focus();
      }
    } catch (error) {
      status.textContent = error.message;
      more.hidden = false;
      more.textContent = "Retry loading";
    } finally {
      more.disabled = false;
    }
  }
  more.addEventListener("click", () => appendPage(true));
  appendPage(false);
  return branch;
}

function collection(className, label, description, values, render) {
  if (!values.length) return treeLine("span", label, description);
  return disclosure(className, label, description, () => childPages(values.length,
    (start, end) => values.slice(start, end).map((value, index) => render(value, start + index))));
}

function countLabel(count, singular, plural = singular + "s") {
  return formatCount(count) + " " + (count === 1 ? singular : plural);
}

function stringNode(label, value, display = String) {
  if (value.length <= 88) {
    const text = display(value);
    if (!text.includes("\n")) return treeLine("span", label, text);
  }
  return disclosure("large-value", label, display(value.slice(0, 72)) + "…", () =>
    element("pre", "", display(value)));
}

function dataNode(value, label = "") {
  if (Array.isArray(value)) {
    return collection("value-node", label, "Array · " + countLabel(value.length, "item"), value,
      (child, index) => dataNode(child, "[" + index + "]"));
  }
  if (value !== null && typeof value === "object") {
    const keys = Object.keys(value);
    return collection("value-node", label, "Record · " + countLabel(keys.length, "field"), keys,
      key => dataNode(value[key], /^[A-Za-z_][A-Za-z0-9_]*$/.test(key) ? key : quotedText(key)));
  }
  return stringNode(label, textValue(value));
}

// Escape invisible controls as well as JSON's quotes, backslashes and control characters.
function quotedText(value) {
  return JSON.stringify(value).replace(/[\u007f-\u009f\u00ad\u061c\u200b-\u200f\u2028-\u202e\u2060-\u206f\ufeff]/g,
    char => "\\u" + char.charCodeAt(0).toString(16).padStart(4, "0"));
}

function mapEntry(entry, index) {
  if (entry.key.type === "text" && entry.key.value.length <= 60) {
    return cborNode(entry.value, quotedText(entry.key.value));
  }
  return disclosure("cbor-node", "", "Entry [" + index + "]", () => {
    const group = element("div", "tree-branch");
    group.append(cborNode(entry.key, "Key"), cborNode(entry.value, "Value"));
    return group;
  });
}

function cborNode(node, label = "") {
  switch (node.type) {
    case "array":
      return collection("cbor-node", label, "Array · " + countLabel(node.items.length, "item"), node.items,
        (item, index) => cborNode(item, "[" + index + "]"));
    case "map":
      return collection("cbor-node", label, "Map · " + countLabel(node.entries.length, "entry", "entries"),
        node.entries, mapEntry);
    case "tag":
      return disclosure("cbor-node", label, "Tag " + node.tag, () => {
        const group = element("div", "tree-branch");
        group.append(cborNode(node.value, "Value"));
        return group;
      });
    case "text": return stringNode(label, node.value, text => "Text " + quotedText(text));
    case "bytes": return stringNode(label, node.hex, hex => "Bytes h'" + hex + "'");
    case "float": return treeLine("span", label, "Float" + node.bits + " " + node.value + " (0x" + node.hex + ")");
    case "integer": return treeLine("span", label, "Integer " + node.value);
    case "boolean": return treeLine("span", label, "Boolean " + node.value);
    case "simple": return treeLine("span", label, "Simple " + node.value);
    default: return treeLine("span", label, node.type);
  }
}

function resultCell(value, type, runId, row, field, bottle) {
  if (field === "value" && typeof bottle === "string" && value != null) {
    const holder = element("div", "recipe-bottle");
    if (globalThis.GatewayBottleTable?.mount(holder, value, bottle)) return holder;
    // Standalone builds without the Gateway shell can use the native record tree.
    if (!globalThis.GatewayBottleTable && typeof value === "string" && value.startsWith("{")) {
      try { return dataNode(JSON.parse(value)); } catch { /* Plain text is still a valid result. */ }
    }
  }
  if (type === "cbor") {
    const root = cborNode(value);
    root.classList.add("cbor-cell");
    return root;
  }
  if (runId && type?.startsWith("list<") && typeof value === "string") {
    const match = /^\[(\d+) rows\]$/.exec(value);
    if (match) {
      const count = Number(match[1]);
      const title = countLabel(count, "row");
      if (!count) return treeLine("span", "", title);
      return disclosure("row-list", "", title, () => childPages(count, async start => {
        const params = new URLSearchParams({ row, field, offset: start });
        const page = await api("/api/cell/" + encodeURIComponent(runId) + "?" + params);
        if (page.offset !== start || page.count !== count) {
          throw new Error("Unexpected page of result data.");
        }
        return page.items.map((item, index) => dataNode(item, "[" + (start + index) + "]"));
      }));
    }
  }
  return dataNode(value);
}

function makeTable(columns, records, rowOffset, types = new Map()) {
  const table = element("table");
  const header = table.createTHead().insertRow();
  const labels = rowOffset === undefined ? columns : ["Row", ...columns];
  for (const label of labels) {
    const th = element("th", "", label);
    th.scope = "col";
    header.append(th);
  }
  const body = table.createTBody();
  records.forEach((record, index) => {
    const tr = body.insertRow();
    if (rowOffset !== undefined) tr.insertCell().textContent = formatCount(rowOffset + index + 1);
    for (const column of columns) {
      tr.insertCell().append(resultCell(record?.[column], types.get(column), state.run?.run_id, rowOffset + index, column, record?.bottle));
    }
  });
  return table;
}

function fieldsFor(records) {
  return [...new Set(records.flatMap(record => Object.keys(record || {})))];
}

function renderRows() {
  const run = state.run;
  const rows = run.rows || [];
  const types = new Map((run.schema || []).map(field => [field.name, field.type]));
  const columns = types.size ? [...types.keys()] : fieldsFor(rows);
  byId("result-rows").replaceChildren(rows.length
    ? makeTable(columns, rows, state.offset, types) : element("p", "pane-note", run.status === "bounded" ? "The preview reached its limit before displaying a row." : "No matching rows."));
}

function renderEvidence() {
  const pane = byId("result-evidence");
  const run = state.run;
  pane.replaceChildren(element("p", "evidence-text", textValue(run.evidence) || "No evidence description returned."));
  const anchors = run.anchors || [];
  if (anchors.length) {
    pane.append(element("h3", "evidence-heading", "Block anchors"), makeTable(fieldsFor(anchors), anchors));
  } else if (!run.source_receipts?.length) {
    pane.append(element("p", "pane-note", "No block anchors returned."));
  }
  if (run.source_receipts?.length) {
    pane.append(element("h3", "evidence-heading", "Gateway acquisition receipts"),
      makeTable(fieldsFor(run.source_receipts), run.source_receipts));
  }
  if (run.checks?.length) {
    pane.append(element("h3", "evidence-heading", "Recorded checks"), makeTable(fieldsFor(run.checks), run.checks));
  }
}

function renderFooter() {
  const run = state.run;
  if (!run) return;
  const parts = [];
  if (run.kind) parts.push(run.kind);
  if (run.status) parts.push(run.status);
  if (run.metrics?.header_reads) parts.push("Headers read " + formatCount(run.metrics.header_reads));
  if (run.metrics?.blocks_decoded != null) parts.push("Blocks decoded " + formatCount(run.metrics.blocks_decoded));
  if (run.metrics?.saved_rows_read != null) parts.push("Saved rows read " + formatCount(run.metrics.saved_rows_read));
  if (!run.run_id && run.rows?.length < run.count) parts.push("Showing the first " + formatCount(run.rows.length) + " rows");
  if (state.runRevision !== state.revision) parts.push("Recipe or scope changed since this run");
  byId("result-info").textContent = parts.join(" · ");
  byId("pagination").hidden = !run.run_id || run.count <= pageSize || state.view !== "rows";
  byId("previous").disabled = state.paging || state.offset === 0;
  byId("next").disabled = state.paging || state.offset + pageSize >= run.count;
  byId("page-label").textContent = formatCount(state.offset + 1) + "–" + formatCount(Math.min(state.offset + pageSize, run.count)) + " of " + formatCount(run.count);
}

function setView(view) {
  state.view = view;
  document.querySelectorAll("[data-view]").forEach(button => {
    const selected = button.dataset.view === view;
    button.setAttribute("aria-pressed", selected);
    byId("result-" + button.dataset.view).hidden = !selected;
  });
  renderFooter();
}

function resultMode(saved, request) {
  byId("test-mode").setAttribute("aria-pressed", String(!saved));
  byId("saved-mode").setAttribute("aria-pressed", String(saved));
  byId("test-results").hidden = saved;
  byId("saved-results").hidden = !saved;
  byId("result-actions").hidden = saved || !state.run?.run_id;
  document.dispatchEvent(new CustomEvent("gateway:results-mode", {detail:{
    saved, id:request?.id || (draft.registered?.path === trackRecipePath ? draft.registered.id : undefined),
    height:request?.height
  }}));
}
byId("test-mode").onclick = () => resultMode(false);
byId("saved-mode").onclick = () => resultMode(true);
document.addEventListener("gateway:show-saved-results", event => {
  resultMode(true, event.detail);
  byId("results").scrollIntoView({block:"start"});
});

function presentRun(run, revision) {
  resultMode(false);
  state.run = run;
  state.runRevision = revision;
  state.offset = 0;
  state.paging = false;
  byId("empty-results").hidden = true;
  byId("result-content").hidden = false;
  byId("result-count").hidden = false;
  byId("result-count").textContent = formatCount(run.count) + (run.count === 1 ? " row" : " rows");
  byId("result-actions").hidden = !run.run_id;
  const download = byId("download-result");
  if (run.run_id) download.href = "/api/export/" + encodeURIComponent(run.run_id);
  else download.removeAttribute("href");
  const schema = run.schema || [];
  byId("result-schema").replaceChildren(schema.length
    ? makeTable(["name", "type"], schema) : element("p", "pane-note", "No schema fields returned."));
  renderRows();
  renderEvidence();
  setView(run.status === "bounded" && !run.count ? "evidence" : "rows");
  feedback("result-feedback");
}

async function applyRecipe(action, fetchMissing = false) {
  if (state.busy) return;
  const revision = state.revision;
  const running = action === "run";
  try {
    if (!recipe.value.trim()) throw new Error("Enter a recipe before choosing " + (running ? "Run test." : "Validate."));
    const native = isIndexRecipe();
    const source = native && !running ? { mode: sourceMode(true) } : getSource();
    const start = source.start ?? source.height ?? source.heights?.[0];
    const origin = stateOrigin(recipe.value);
    if (running && origin !== null && start !== undefined && start !== origin) {
      feedback("editor-feedback", "This recipe starts at block " + origin + ". ", "error");
      const align = element("button", "button outline", "Start draft at " + start);
      align.type = "button";
      align.addEventListener("click", () => {
        recipe.value = recipe.value.replace(/^[ \t]*state[ \t]+from[ \t]+\d+[ \t]*$/mi, "state from " + start);
        updateCode();
        feedback("editor-feedback", "Draft starts at block " + start + ". Run test to check the results.");
      });
      byId("editor-feedback").append(align);
      return;
    }
    const payload = { recipe: recipe.value, source };
    if (native && running && fetchMissing) payload.fetch_missing = true;
    state.busy = true;
    byId("run").disabled = byId("validate").disabled = true;
    const fromNode = running && !native && state.catalog.node && !["paste","saved"].includes(payload.source.mode);
    feedback("editor-feedback", fromNode || fetchMissing ? "Acquiring and checking selected Bitcoin blocks…" :
      (running ? "Running test…" : "Validating recipe…"));
    const result = native ? await api(indexRecipePath, { ...payload, action }) : await api("/api/" + action, payload);
    if (running) {
      presentRun(result, revision);
      if (fromNode) refreshCatalog();
      feedback("editor-feedback", result.status === "bounded"
        ? "Preview limit reached. See the test evidence for details."
        : "Test finished with " + formatCount(result.count) + (result.count === 1 ? " row." : " rows."));
      const link = element("a", "", "View test results");
      link.href = "#results";
      byId("editor-feedback").append(" ", link);
    } else if (revision === state.revision) {
      if (!result.valid) throw new Error(result.message || "Validation failed.");
      feedback("editor-feedback", result.message || "Recipe validated.");
      if (result.schema?.length) {
        const fields = result.schema.map(field => field.name + " (" + field.type + ")").join(", ");
        byId("editor-feedback").append(element("span", "schema-summary", fields));
      }
    }
  } catch (error) {
    if (revision === state.revision) {
      feedback("editor-feedback", error.message, "error");
      if (running && !fetchMissing && error.canFetch) {
        const retry = element("button", "button outline", "Fetch and run test");
        retry.type = "button";
        retry.addEventListener("click", () => applyRecipe("run", true));
        byId("editor-feedback").append(" ", retry);
      }
    }
  } finally {
    state.busy = false;
    byId("run").disabled = byId("validate").disabled = false;
  }
}

async function changePage(offset) {
  const run = state.run;
  if (!run?.run_id || state.paging || offset < 0 || offset >= run.count) return;
  state.paging = true;
  renderFooter();
  feedback("result-feedback");
  try {
    const page = await api("/api/result/" + encodeURIComponent(run.run_id) + "?offset=" + offset);
    if (state.run !== run) return;
    run.rows = page.rows || [];
    if (page.anchors) run.anchors = page.anchors;
    state.offset = offset;
    renderRows();
    renderEvidence();
    byId("result-rows").scrollTop = 0;
  } catch (error) {
    if (state.run === run) feedback("result-feedback", error.message, "error");
  } finally {
    if (state.run === run) {
      state.paging = false;
      renderFooter();
    }
  }
}

function openSave() {
  const run = state.run;
  if (!run?.run_id) return;
  state.saveTarget = run;
  byId("result-name").value = "";
  byId("save-details").textContent = formatCount(run.count) + " rows · " + run.kind;
  feedback("save-feedback");
  byId("save-dialog").showModal();
  byId("result-name").focus();
}

async function saveResult(event) {
  event.preventDefault();
  const run = state.saveTarget;
  const name = byId("result-name").value.trim();
  if (!run || byId("save-submit").disabled) return;
  if (!name) {
    feedback("save-feedback", "Enter a name for this result.", "error");
    return;
  }
  byId("save-submit").disabled = true;
  try {
    const { producer } = await api("/api/save", { run_id: run.run_id, name });
    state.catalog.producers = [producer, ...state.catalog.producers.filter(item => item.id !== producer.id)];
    renderCatalog();
    byId("save-dialog").close();
    if (run === state.run) {
      feedback("result-feedback", "Saved as “" + producer.name + "”. Result ID ");
      byId("result-feedback").append(element("code", "wrap-id", producer.id));
    }
  } catch (error) {
    feedback("save-feedback", error.message, "error");
  } finally {
    byId("save-submit").disabled = false;
  }
}

recipe.addEventListener("input", updateCode);
["click", "keyup", "select", "focus"].forEach(type => recipe.addEventListener(type, updateCursor));
recipe.addEventListener("scroll", () => { byId("line-numbers").scrollTop = recipe.scrollTop; });
recipe.addEventListener("keydown", event => {
  if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
    event.preventDefault();
    applyRecipe("run");
  }
});
byId("run").title = "Run test (Ctrl or Command + Enter)";
byId("run").addEventListener("click", () => applyRecipe("run"));
byId("validate").addEventListener("click", () => applyRecipe("validate"));
byId("register-index-recipe").addEventListener("click", registerIndexRecipe);
byId("save-recipe-form").addEventListener("submit", saveTrackRecipe);
byId("add-saved-track").addEventListener("click", addSavedTrack);
document.querySelectorAll("[data-mode]").forEach(button => button.addEventListener("click", () => {
  if (state.mode === button.dataset.mode) return;
  state.mode = button.dataset.mode;
  changed();
  updateScope();
}));
document.querySelectorAll(".source-fields input, .source-fields textarea").forEach(field => field.addEventListener("input", changed));
byId("height").addEventListener("input", () => { state.needsDefaultHeight = false; });
document.querySelectorAll("[data-view]").forEach(button => button.addEventListener("click", () => setView(button.dataset.view)));
byId("previous").addEventListener("click", () => changePage(state.offset - pageSize));
byId("next").addEventListener("click", () => changePage(state.offset + pageSize));
byId("save-button").addEventListener("click", openSave);
byId("save-form").addEventListener("submit", saveResult);
byId("reference-button").addEventListener("click", () => byId("reference").showModal());
byId("index-recipes-button").addEventListener("click", openIndexRecipes);
byId("tutorials-button").addEventListener("click", openTutorials);
byId("tutorial-query").addEventListener("input", renderTutorialList);
byId("tutorial-copy").addEventListener("click", copyTutorialRecipe);
byId("tutorial-back").addEventListener("click", () => {
  showTutorialIndex();
  tutorialIndexButton.focus({ preventScroll: true });
  tutorialDialog.scrollTop = tutorialIndexPosition;
});
byId("library-button").addEventListener("click", () => {
  feedback("library-feedback");
  byId("library").showModal();
  refreshCatalog();
});
document.querySelectorAll("[data-close]").forEach(button => button.addEventListener("click", () => button.closest("dialog").close()));
document.addEventListener("keydown", event => {
  if (parent === window || event.defaultPrevented || event.isComposing || event.repeat ||
      event.ctrlKey || event.metaKey || event.altKey || event.shiftKey ||
      event.target.closest("input, textarea, select, [contenteditable]") || document.querySelector("dialog[open]")) return;
  if (event.code === "Backquote" || event.key === "Escape") {
    event.preventDefault();
    parent.postMessage({ type: "gateway:recipe-panel-shortcut", code: event.code, key: event.key }, location.origin);
  }
});
updateScope();
updateLineNumbers();
refreshCatalog();
window.addEventListener("message",event=>{
  if (event.source !== parent || event.origin !== location.origin || event.data?.type !== "gateway:table-recipe") return;
  const {recipe: text,title,height} = event.data;
  if(typeof text === "string" && text.length <= 16384 && typeof title === "string" && Number.isSafeInteger(height) && height>=0) {
    useIndexRecipe({recipe:text,title},false,height);
  }
});
if(parent!==window)parent.postMessage({type:"gateway:recipe-editor-ready"},location.origin);
