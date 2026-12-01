// CodeMirror for queries, loaded only when the SQL drawer is opened.
import { autocompletion, closeBrackets, completionKeymap } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { MariaSQL, PostgreSQL, sql } from '@codemirror/lang-sql'
import { bracketMatching } from '@codemirror/language'
import { EditorState, Prec } from '@codemirror/state'
import { drawSelection, EditorView, keymap, lineNumbers, placeholder } from '@codemirror/view'
import { panelTheme } from '@/features/editor/editor-view'

export type SqlOptions = { text: string; postgres: boolean; tables: string[]; onChange: (text: string) => void; onRun: () => void }

export function mountSql(parent: HTMLElement, { text, postgres, tables, onChange, onRun }: SqlOptions) {
  const view = new EditorView({
    parent,
    state: EditorState.create({
      doc: text,
      extensions: [
        // before the default keys, which insert a line with the same one
        Prec.highest(keymap.of([{ key: 'Mod-Enter', run: () => { onRun(); return true } }])),
        lineNumbers(), drawSelection(), history(), bracketMatching(), closeBrackets(), autocompletion(), panelTheme,
        sql({ dialect: postgres ? PostgreSQL : MariaSQL, schema: Object.fromEntries(tables.map(t => [t, []])), upperCaseKeywords: true }),
        // Tab is left to the browser: it moves out of the field
        keymap.of([...defaultKeymap, ...historyKeymap, ...completionKeymap]),
        placeholder('SELECT … (Ctrl+Enter runs it)'),
        EditorView.contentAttributes.of({ 'aria-label': 'SQL query', spellcheck: 'false', autocapitalize: 'off' }),
        EditorView.updateListener.of(u => { if (u.docChanged) onChange(u.state.doc.toString()) }),
      ],
    }),
  })
  view.focus()
  return () => view.destroy()
}
