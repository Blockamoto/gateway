"""Reviewed local reading material for the Windows installer."""

def guide_names(version: str) -> tuple[str, ...]:
    return (
        f'TESTING-{version}.md',
        'INDEXING-GUIDE.md',
        'GLOBAL-TABLES.md',
        'CHILD-TABLES.md',
        'TABLE-SECONDARY-INDEXES.md',
        'TABLE-TIMELINE.md',
    )
