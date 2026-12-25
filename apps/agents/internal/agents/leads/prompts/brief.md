Find up to {{.MaxLeads}} new leads.
{{- if .Criteria}}
Who to look for: {{.Criteria}}
{{- end}}
{{- if .Location}}
Where: {{.Location}}
{{- end}}
{{- if .Industries}}
Industries: {{join .Industries "; "}}
{{- end}}
{{- if .Services}}
Only for these services: {{join .Services "; "}}
{{- end}}
{{- if .Companies}}
Check these companies first:
{{- range .Companies}}
- {{.Name}} ({{.Website}})
{{- end}}
{{- end}}
{{- if not (or .Criteria .Location .Industries .Companies)}}
No other brief: find the businesses that fit services.md best.
{{- end}}

Save only the companies that pass the three questions in step 3. Fewer
leads, or none, is better than a wrong one.
