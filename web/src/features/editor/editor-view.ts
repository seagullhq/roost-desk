// CodeMirror, loaded only by the editor page.
import { autocompletion, closeBrackets, closeBracketsKeymap, completeAnyWord, completionKeymap } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { bracketMatching, foldGutter, foldKeymap, HighlightStyle, indentOnInput, syntaxHighlighting } from '@codemirror/language'
import { highlightSelectionMatches, search, searchKeymap } from '@codemirror/search'
import { Compartment, EditorState } from '@codemirror/state'
import { drawSelection, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers } from '@codemirror/view'
import { tags as t } from '@lezer/highlight'
import { languageOf } from './languages'

const language = new Compartment()

// the colors are the variables of the panel, so the dark theme applies by itself
const theme = EditorView.theme({
  '&': { height: '100%', backgroundColor: 'var(--color-white)', color: 'var(--color-slate-900)' },
  '.cm-scroller': { fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace', lineHeight: '1.6' },
  '.cm-content': { caretColor: 'var(--color-slate-900)' },
  '.cm-cursor': { borderLeftColor: 'var(--color-slate-900)' },
  '.cm-gutters': { backgroundColor: 'var(--color-slate-50)', color: 'var(--color-slate-500)', borderRight: '1px solid var(--color-slate-200)' },
  '.cm-activeLine': { backgroundColor: 'color-mix(in srgb, var(--color-slate-100) 55%, transparent)' },
  '.cm-activeLineGutter': { backgroundColor: 'var(--color-slate-100)' },
  '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground': { backgroundColor: 'var(--color-indigo-100)' },
  '.cm-selectionMatch, .cm-searchMatch': { backgroundColor: 'var(--color-amber-100)' },
  '.cm-panels': { backgroundColor: 'var(--color-slate-50)', color: 'var(--color-slate-800)' },
  '.cm-panels input, .cm-panels button': { backgroundImage: 'none', backgroundColor: 'var(--color-white)', color: 'inherit', border: '1px solid var(--color-slate-300)', borderRadius: '4px' },
  '.cm-panels-top': { borderBottom: '1px solid var(--color-slate-200)' },
  '.cm-tooltip': { backgroundColor: 'var(--color-white)', border: '1px solid var(--color-slate-200)' },
  // below 16px a phone zooms the page on focus
  '@media (max-width: 767px)': { '.cm-content': { fontSize: '16px' } },
})

const highlight = HighlightStyle.define([
  { tag: [t.keyword, t.operatorKeyword, t.modifier], color: 'var(--color-violet-700)' },
  { tag: [t.string, t.special(t.string), t.regexp], color: 'var(--color-emerald-700)' },
  { tag: [t.number, t.bool, t.null, t.atom], color: 'var(--color-amber-700)' },
  { tag: [t.comment, t.meta], color: 'var(--color-slate-500)', fontStyle: 'italic' },
  { tag: [t.propertyName, t.attributeName, t.definition(t.variableName), t.function(t.variableName)], color: 'var(--color-indigo-700)' },
  { tag: [t.tagName, t.typeName, t.className], color: 'var(--color-red-700)' },
  { tag: t.heading, fontWeight: 'bold' },
])

// the look of every code field of the panel
export const panelTheme = [theme, syntaxHighlighting(highlight)]

export function createState(text: string, path: string, readOnly: boolean) {
  return EditorState.create({
    doc: text,
    extensions: [
      lineNumbers(), highlightActiveLine(), highlightActiveLineGutter(), drawSelection(),
      history(), foldGutter(), indentOnInput(), bracketMatching(), closeBrackets(),
      syntaxHighlighting(highlight), theme,
      autocompletion({ override: [completeAnyWord] }),
      search({ top: true }), highlightSelectionMatches(),
      keymap.of([...closeBracketsKeymap, ...defaultKeymap, ...searchKeymap, ...historyKeymap, ...foldKeymap, ...completionKeymap, indentWithTab]),
      EditorState.readOnly.of(readOnly),
      EditorView.contentAttributes.of({ 'aria-label': `Content of ${path}`, autocapitalize: 'off', spellcheck: 'false' }),
      language.of([]),
    ],
  })
}

export type Change = { path: string; state: unknown; text?: string; line: number; column: number }

// one view for all the open files: each keeps its own state
export function mount(parent: HTMLElement, onChange: (c: Change) => void) {
  let shown = ''
  const report = (view: EditorView, edited: boolean) => {
    const head = view.state.selection.main.head
    const line = view.state.doc.lineAt(head)
    onChange({ path: shown, state: view.state, text: edited ? view.state.doc.toString() : undefined, line: line.number, column: head - line.from + 1 })
  }
  const view = new EditorView({
    parent,
    dispatchTransactions: (transactions, v) => {
      v.update(transactions)
      report(v, transactions.some(t => t.docChanged))
    },
  })
  return {
    show(path: string, state: unknown, text: string, readOnly: boolean) {
      shown = path
      view.setState(state instanceof EditorState ? state : createState(text, path, readOnly))
      report(view, false)
      languageOf(path)?.load().then(extension => {
        if (shown === path) view.dispatch({ effects: language.reconfigure(extension) })
      }, () => { /* plain text */ })
    },
    destroy: () => view.destroy(),
  }
}
