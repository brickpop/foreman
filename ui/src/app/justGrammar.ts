import type { Refractor, Syntax } from "refractor/core";

// A grammar for justfiles (https://just.systems), which Prism doesn't have: comments, strings,
// `{{ … }}`, `[attributes]`, assignments, recipe headers and the keywords. A recipe's body is
// read with these same rules, not as shell.

export const just: Syntax = Object.assign(
  (Prism: Refractor) => {
    // Column 0 only: a recipe's body is indented. These first, before a string inside them
    // splits the line.
    Prism.languages.just = {
      attribute: { pattern: /^\[[^\]\n]+\]/m, alias: "constant", greedy: true },
      variable: /^[A-Za-z_][\w-]*(?=\s*:=)/m,
      function: /^@?[A-Za-z_][\w-]*(?=[^\n:]*:(?!=))/m,
      string: {
        pattern: /"""[\s\S]*?"""|'''[\s\S]*?'''|"(?:\\.|[^"\\\n])*"|'[^'\n]*'/,
        greedy: true,
      },
      // After strings: a # inside one ("#fff", a URL's #anchor) isn't a comment.
      comment: { pattern: /#.*/, greedy: true },
      interpolation: {
        pattern: /\{\{[\s\S]*?\}\}/,
        inside: { punctuation: /^\{\{|\}\}$/, operator: /==|!=|\+|\//, keyword: /\b(?:if|else)\b/ },
      },
      keyword: /^(?:alias|export|import|mod|set)(?![\w-])|\b(?:if|else)\b/m,
      operator: /:=|==|!=|=~|&&|\|\||[+/]/,
      punctuation: /[:(){}[\],]/,
    };
  },
  { displayName: "just", aliases: [] as string[] },
);
