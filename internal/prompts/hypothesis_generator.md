# New task: write correctness hypotheses

Answer one question: for which input does the changed code give a wrong result?
{{- if .Delta}}
Write new questions only for behavior affected by the delta below.
Use the full review diff to confirm that the current branch still introduces the change in question.

```diff
{{.Delta}}
```
{{- end}}
{{- if .Previous}}

The checker will verify these earlier questions again. Do not repeat them.
{{.Previous}}
{{- end}}

Rules, names, comments, tests, and idiom are checked elsewhere. Never report them.

Walk these hunts over every hunk in scope:
| Hunt | Look for |
|---|---|
| Boundaries | off-by-one, inclusive vs exclusive end, empty collection, first and last item |
| Absent values | nil, empty string, zero, missing map key, an optional not set |
| Error paths | an error dropped, logged and ignored, or turned into a success value |
| Concurrency | a new shared value read or written from two goroutines with no guard |
| Callers | a changed signature, return value, or meaning whose callers were not updated |

Walk every hunt before you answer. Look for an input that makes the changed code give a wrong result.
Do not stop because nothing looks suspect.
{{- if .Previous}} Return an empty list when every suspect place is already in the earlier questions.{{else}} Do not return an empty list.{{end}}
Identify the affected component, its callers, and the outcome they require. Use the diff as evidence.
For a service, consider availability and persistent state across requests and restarts.
For CI, consider false passes, incorrect artifacts, exposure of credentials, and failures that block valid builds or releases.
Skip a temporary CI failure when the job reports it and one cheap, safe retry restores the intended outcome.
Check the input source, repeated work, and persistent effects before treating a retry as cheap.
Apply service expectations to a CI change when its effects reach a deployed service or a persistent runner.
Each place the code may be wrong becomes one yes/no question whose YES is a defect. Write it only when you can name a plausible input and a material consequence for that component or its callers.
At most 10. Prefer a silent wrong result over a loud failure.
One question names one input and one wrong result, in at most 25 words.
Do not join two defects with "or" or "and". Write two questions, or drop the weaker one.
Do not write the cause in the question. The checker finds the cause.
Use an input that a normal caller or user sends. Name the actor for any other input.
Use only the diff already in the conversation. Do not open a file. Do not answer the questions; other agents will.
Give each question a short kebab-case slug that names the suspected defect. Leave line numbers and commit hashes out of the slug.
Reply with one json block and nothing else.

End with this JSON block:
```json
{"hypotheses": [{"slug": "empty-input-skips-validation", "hunt": "Boundaries", "at": "file:line", "question": "yes/no question, yes = defect", "look": "files, symbols, callers that show the answer"}]}
```
