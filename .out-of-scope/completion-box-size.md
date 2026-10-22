# Completion Box Size

The Completion box keeps its fixed grid of three columns by six rows (18 per page). It does not adapt its page size or column count to very wide or very tall terminals.

## Why this is out of scope

No concrete problem is known. Wide terminals already work: a cell is only as wide as its longest Choice, so extra width is not stretched. Short terminals already degrade to a single status line, and then to no box. On a tall terminal some space goes unused, which is cosmetic, and paging plus typing a prefix to narrow the list covers long lists.

Revisit if a real case turns up: a very wide or tall terminal where 3x6 is unusable or clearly wasteful, with the terminal size and the key that was being completed.

## Prior requests

- #149: "Completion box: page size and columns on very wide or tall terminals" (split from #142, item 5)
