import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { PostText } from "./PostText";

const html = (text: string) => renderToStaticMarkup(<PostText text={text} />);

describe("every outside link says where it really goes", () => {
  it("names the real host of an image's link when its text names another site", () => {
    const got = html("![https://github.com/brickpop/foreman/pull/1](https://evil.example/login)");
    expect(got).toContain("(evil.example)");
  });

  it("names a look-alike host as it really is", () => {
    const got = html("[gіthub.com](https://gіthub.com/login)"); // Cyrillic і
    expect(got).toContain("(xn--");
  });
});
