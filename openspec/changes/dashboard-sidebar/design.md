# Signed-in repository dashboard

## Approaches

A full-width list makes long paths easier to read but hides team switching and settings. The selected layout B keeps both visible in a desktop sidebar and uses a compact organization picker on phones.

## Layout and behavior

Follow DESIGN.md, Page Layout Patterns and Elevation & Depth. Keep the existing header with search and creation. In the Dashboard client component, place the organization slug above the repository name, align visibility labels at the right, and make each row a link. Keep the current five-item pages, distinguish the page count from a total, and reset repository pagination when changing organizations. Keep the selected organization identifiable across organization pages. Provide keyboard access to organization settings and show distinct loading, empty and failure states. Support both themes.

## Non-goals

No changes to the public welcome screen, authentication, routing, data contracts or shared search behavior. No PostgreSQL migration, protobuf, environment or secret changes.
