import { useEffect, useState } from "react";
import {
  highlight,
  type Lines,
  languageOf,
  maxLines,
  type Piece,
  type Source,
} from "../app/syntax";

/** A file's text or diff, highlighted by the file's name, once the highlighter has loaded; until
 * then, and for a language we don't highlight or a file past maxLines, none: it shows as plain
 * text. Kept per source, so a diff folded and opened again isn't highlighted twice. */
export function useHighlighted(path: string, source: Source | undefined): Lines | undefined {
  const lang = languageOf(path);
  const [done, setDone] = useState<{ source: Source; lines: Lines }>();
  useEffect(() => {
    if (!source || !lang || done?.source === source || lineCount(source) > maxLines) return;
    let live = true;
    highlight(source, lang).then(
      (lines) => live && setDone({ source, lines }),
      () => {}, // the chunk didn't load: the text stays plain
    );
    return () => {
      live = false;
    };
  }, [source, lang, done]);
  return source !== undefined && done?.source === source ? done.lines : undefined;
}

function lineCount(source: Source): number {
  return typeof source === "string" ? source.replace(/\n$/, "").split("\n").length : source.length;
}

/** A highlighted line: each run as text, in a span per token it sits in, which styles.css
 * colours (.token.<type>). */
export function HighlightedLine({ pieces }: { pieces: Piece[] }) {
  // biome-ignore lint/suspicious/noArrayIndexKey: a line's runs are positional
  return pieces.map((p, i) => <Run key={i} text={p.text} classes={p.classes} />);
}

function Run({ text, classes }: Piece) {
  if (classes.length === 0) return text;
  return (
    <span className={classes[0]}>
      <Run text={text} classes={classes.slice(1)} />
    </span>
  );
}
