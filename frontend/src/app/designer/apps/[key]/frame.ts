/** The name of a frame that shows the draft of an app. It says both names of the app: the page in the
 *  frame begins without the table of ids, and its address may hold either. */
export const frameOf = (d: { key: string; id?: string }) => ["cm-draft", d.key, d.id].filter(Boolean).join(":");
