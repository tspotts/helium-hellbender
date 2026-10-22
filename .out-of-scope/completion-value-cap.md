# Completion Value Cap

The Completion box does not cap or withhold values for keys with many distinct values (ids, timestamps).

## Why this is out of scope

The worry was that an Attribute such as `instance_id` would produce thousands of Completions, with a full sort on each keystroke and a long list to page through. Tried in the Picker with `instance_id`, it does not feel like a problem: the box pages 18 at a time, and typing a prefix narrows the list in place, which is the useful way to use such a key. A distinct-value threshold would remove that use, and a "+N more" line would be a dead end on a list the user cannot page to the end.

No slowdown was measured, and no Attribute has been found where paging becomes unusable.

Revisit if either shows up: a measurable per-keystroke delay on a large Cache, or a real key whose values make the box unusable. The option worth trying first is to cap only the unfiltered case (nothing typed after the separator) and keep full matching once the user types.

## Prior requests

- #148: "Completion: cap values for high-cardinality Attributes" (split from #142, item 3)
