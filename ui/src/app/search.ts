// Reading a URL's search values. The router parses each as JSON when it can, so
// `?history=1` arrives as the number 1 and `?history=true` as true.

/** A non-empty string, else none. */
export const text = (v: unknown) => (typeof v === "string" && v !== "" ? v : undefined);

/** A flag: on for `1` or `true`, however it was parsed. */
export const flag = (v: unknown) => v === true || v === 1 || v === "1" || v === "true";
