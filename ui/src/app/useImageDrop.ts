import { useMutation } from "@tanstack/react-query";
import { type ClipboardEvent, type DragEvent, useRef, useState } from "react";
import { ApiError, type ImageSource, useClient } from "../api/client";
import { carriesFiles, imageRefusal, imageSentences, insertAt, pathText } from "./images";

// A drop and paste target for an image (app/images.ts): the Session's terminal, its Line box,
// a topic's composer. It checks the file, saves it in the project's inbox, then gives the
// target the text to type. One image at a time: while one is being added, a drag shows no
// highlight and a drop or an image paste does nothing.

/** Where the path goes: typed at the cursor, and the keyboard put there. */
export type ImageTarget = { insert(text: string): void; focus(): void };

export type ImageDrop = {
  /** Files are being dragged over the target. */
  over: boolean;
  adding: boolean;
  /** Why the last image wasn't added (or its path wasn't typed). */
  error?: string;
  /** The last image was added: screen readers hear so. */
  added: boolean;
  /** Clears the error and the added note (the next edit, or Dismiss). */
  clear(): void;
  /** The target's drag events. */
  zone: {
    onDragEnter(e: DragEvent): void;
    onDragOver(e: DragEvent): void;
    onDragLeave(e: DragEvent): void;
    onDrop(e: DragEvent): void;
  };
  /** The target's paste: a file is added when no plain text comes with it, or only its name (a
   * file copied in Finder); other text pastes as usual, even with an image beside it (a
   * spreadsheet's cells copy as both). */
  onPaste(e: ClipboardEvent): void;
};

export function useImageDrop(project: string, target: ImageTarget): ImageDrop {
  const client = useClient();
  const to = useRef(target);
  to.current = target;
  const [over, setOver] = useState(false);
  const [note, setNote] = useState<{ error: string } | "added">();
  const upload = useMutation({
    mutationFn: ({ file, source }: { file: File; source: ImageSource }) =>
      client.home.addToInbox(project, file, source),
  });
  // Set at once, where isPending shows only after the next render.
  const busy = useRef(false);
  const take = (files: File[], source: ImageSource) => {
    // No file at all (a folder, in some browsers): nothing to add.
    if (busy.current || files.length === 0) return;
    const refused = imageRefusal(files, source);
    if (refused) return setNote({ error: refused });
    setNote(undefined);
    busy.current = true;
    upload.mutate(
      { file: files[0], source },
      {
        onSuccess: (saved) => {
          const text = pathText(saved.path);
          if (text === undefined) return setNote({ error: imageSentences.cantType });
          to.current.insert(text);
          setNote("added");
        },
        // The server's sentence as it is; no answer at all, a fetch that failed, says so.
        onError: (e) =>
          setNote({ error: e instanceof ApiError ? e.message : imageSentences.noAnswer }),
        onSettled: () => {
          busy.current = false;
        },
      },
    );
  };
  /** A drag the target takes: files, and no image being added. */
  const takes = (e: DragEvent) => carriesFiles(e.dataTransfer) && !busy.current;
  return {
    over,
    adding: upload.isPending,
    error: typeof note === "object" ? note.error : undefined,
    added: note === "added",
    clear: () => setNote(undefined),
    zone: {
      onDragEnter: (e) => {
        if (!takes(e)) return;
        e.preventDefault();
        setOver(true);
      },
      onDragOver: (e) => {
        if (!takes(e)) return;
        e.preventDefault();
        e.dataTransfer.dropEffect = "copy";
        setOver(true);
      },
      // Leaving for a child of the target is still over it.
      onDragLeave: (e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(false);
      },
      onDrop: (e) => {
        if (!takes(e)) return;
        e.preventDefault();
        setOver(false);
        to.current.focus();
        take([...e.dataTransfer.files], "drop");
      },
    },
    onPaste: (e) => {
      const files = [...(e.clipboardData?.files ?? [])];
      if (files.length === 0 || !onlyNames(e.clipboardData.getData("text/plain"), files)) return;
      // Before the terminal's own paste (a capture listener): its text is not typed.
      e.preventDefault();
      e.stopPropagation();
      take(files, "paste");
    },
  };
}

/** Whether a paste's plain text is nothing, or only its files' names, one a line. */
function onlyNames(text: string, files: File[]): boolean {
  const names = new Set(files.map((f) => f.name));
  return text
    .split(/\r?\n/)
    .filter((line) => line.trim() !== "")
    .every((line) => names.has(line.trim()));
}

/** Types text into a text box at its selection (app/images.ts insertAt), through its setter,
 * then puts the cursor after it. */
export function typeInto(
  box: HTMLTextAreaElement,
  setValue: (value: string) => void,
  text: string,
): void {
  const next = insertAt(box.value, box.selectionStart, box.selectionEnd, text);
  setValue(next.value);
  // Once React has put the new value in the box.
  requestAnimationFrame(() => box.setSelectionRange(next.caret, next.caret));
}
