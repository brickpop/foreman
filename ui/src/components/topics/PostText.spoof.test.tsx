import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { PostText } from "./PostText";

const html = (text: string) => renderToStaticMarkup(<PostText text={text} />);

describe("an outside link says where it really goes", () => {
  it("names the real host when the link's text names another site", () => {
    const got = html(
      "[https://github.com/brickpop/foreman/pull/evil.example](https://evil.example/login)",
    );
    expect(got).toContain("(evil.example)");
  });
});
