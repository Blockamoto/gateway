# Global tables in Gateway 0.8.0 RC8

Open **Table → Tables → Browse indexed data**. Choose a row level and either **All fields** or a single column. Select **Open**. The new tab combines matching saved ranges. You can open a different level or field in another tab without closing the first one.

The available levels are Blocks, Headers, Transactions, Inputs, Outputs, Witness items, Script tokens and the [child tables](CHILD-TABLES.md) you define. Your formula fields appear under their original level. The main Table tab keeps the expandable block view.

## Follow a result

- **Show** returns to the original nested row when its local parent is available. If the parent is missing you can keep reading the saved result. Searching does not fetch a block from a peer.
- **Related…** opens another table with the current block, transaction, input, output or witness already selected. The heading states the relationship. **Show all rows** removes it.
- Select a field heading to open that column alongside its original positions. **All fields** reopens the full level. A block range or a related row stays selected when you switch projections. Sorting or filtering leaves the positions unchanged.
- **Block range** restricts the tab to a closed interval. A blank end uses the last available height. This control changes the view. The Timeline controls what Gateway collects.
- Choose an exact value or an inclusive range. Either end of a range can be blank. Check the value type, especially for formulas that can return text or numbers. A string containing digits and an integer are distinct. **Clear** removes the search. On a small screen open **Search & order** first.

### Follow a spend

With the relevant fields saved for blocks 0–170, open **Outputs**. Set both ends of **Block range** to 9. On transaction 0, output 0, choose **Related… → Spending inputs**. Gateway matches the transaction ID and the output number. The result is block 170, transaction 1, input 0. **Related… → Referenced output** returns to the original payment.

For this check the saved inputs need their previous transaction IDs and previous output numbers. A missing match only describes the indexed inputs. It cannot establish that an output is unspent.

### Browse inscriptions

1. In **Tables**, load **Inscriptions example**, review the functions and **Save table**. The example uses editable JavaScript and formulas under Witness items.
2. On Timeline choose a bounded range with witness data. Arm **Inscription ID** and the other fields you want, such as **Content type** and **Body bytes**. Review what will be saved before starting. Header data alone cannot supply the witness.
3. Open **Inscriptions** in **Browse indexed data**. Search for a complete inscription ID as text, or open **Body bytes** alone and try a numeric range.
4. From **Witness items** use **Related… → Inscriptions** to restrict the tab to one witness. In block 841,922 the witness at transaction 2006, input 0, item 1 has two inscriptions. Their body sizes are 7,328 and 365 bytes. **Show all rows** restores the wider view.

Inscriptions are one example of the same child table model. Each occurrence keeps its parent position. The inscription ID uses the transaction-wide ordinal, so reordering rows leaves it unchanged.

## Read the coverage

**Coverage & lookups** lists saved intervals by field. Overlapping projections at the same position are combined. A gap means the requested interval has missing coverage. **Not saved** means a row exists but its value is absent from that projection. A dash means an empty result or an inapplicable position. Zero remains a value. A checked block can also have zero matching child rows.

Search considers only the selected column's saved values. The status distinguishes a direct scan, a lookup and a combination of both. If only part of the history is saved, the totals describe that part. A new profile starts without indexed history.

The six built-in header fields come directly from verified header records. Gateway reads the local columns for other saved fields. A custom field must match its saved formula and dependencies. A changed definition may need fresh indexing. You can return to the previous definition to read its results.

## Manage lookup indexes

Each table can be browsed in original position order before you build a lookup. By default, when you arm a supported key, Timeline offers a secondary lookup for TX ID, Previous TX ID, output Value (sats) or a child field named **ID** or ending in ** ID**. An exact **ID** takes priority, then the first matching field. The review lists these lookups before the run. Existing explicit index tabs take priority over defaults, including a manual choice.

- In **Coverage & lookups**, change the automatic setting for future saves. It does not remove existing data.
- Select **Build lookup** for another saved column to index every matching source that overlaps the selected range. If a source extends past the range, the lookup covers that source. Indexes require extra disk space.
- Use the **＋** beside the sheet tabs for a [named index](TABLE-SECONDARY-INDEXES.md) with its own automatic setting, value ordering and exports. This also works for child tables whose fields have no default key.

Opening a global view creates no second copy of the block or witness. A lookup stores keys and positions. If all you need is occasional access to a large script or payload, leave that column on direct reads.

## Limits and recovery

Choose 1, 10, 25, 50 or 100 rows per page. A native query accepts up to 512 source revisions and 256 displayed fields. A projected page over 16 MiB requires fewer rows or a narrower field selection. Use **Block range** to narrow a large search. A search without an index can scan the matching local data.

After a restart Gateway may recheck stored chunks. A tab can open from the saved columns even if the original block is no longer available. If a source changed while you were reading, choose **Refresh**. For a longer check open **Long runs**. Open tabs belong to the current browser and Gateway profile. Export custom definitions before moving to another profile.
