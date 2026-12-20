/**
 * Whether a key was pressed for the page as a whole, and not for a field, a
 * key or a dialog that has the focus.
 */
export function forThePage(e: KeyboardEvent): boolean {
	if (e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey) return false;
	const el = e.target instanceof Element ? e.target : null;
	if (el?.closest('input, textarea, [role=combobox], [role=listbox], [role=dialog], [role=alertdialog], [role=slider], [role=spinbutton], [role=menu]')) return false;
	return e.key !== ' ' || !el?.closest('button, a');
}
