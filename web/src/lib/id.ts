// Unique id for items created in the browser. Not crypto.randomUUID(): it only exists in
// secure contexts, and the panel is also opened over plain HTTP on the server's address.
let last = 0
export const newId = () => `${Date.now().toString(36)}-${(++last).toString(36)}`
