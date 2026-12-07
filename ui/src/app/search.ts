// Reading a URL's search values. The router parses each as JSON when it can, so
// `?history=1` arrives as the number 1 and `?history=true` as true.

/** A non-empty string, else none. */
export const text = (v: unknown) => (typeof v === "string" && v !== "" ? v : undefined);

/** A flag: on for `1` or `true`, however it was parsed. */
export const flag = (v: unknown) => v === true || v === 1 || v === "1" || v === "true";

/** An id the server numbers (a topic's), else none: `?topic=6` arrives as 6, and an old link's
 * quoted `?topic="6"` as the string "6", which counts too. */
export const numberId = (v: unknown) => {
  // A string only as plain digits: Number() would also take "0x10", "1e1" and " 6".
  const n =
    typeof v === "number"
      ? v
      : typeof v === "string" && /^[1-9]\d*$/.test(v)
        ? Number(v)
        : Number.NaN;
  return Number.isSafeInteger(n) && n > 0 ? n : undefined;
};
