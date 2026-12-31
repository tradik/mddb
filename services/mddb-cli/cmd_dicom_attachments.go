package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

// mddb-cli dicom attachments: files added to a clinical event or to the result of
// another examination, such as the report of a laboratory.

func newDicomAttachmentsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "attachments",
		Short: "Add, download and remove the files of a clinical event",
	}
	cmd.AddCommand(newDicomAttachmentsAddCmd(), newDicomAttachmentsGetCmd(),
		newDicomEntryRemoveCmd("attachment", "attachments remove", "dicom/events/0123456789abcdef/attachments/0123456789abcdef"))
	return cmd
}

func newDicomAttachmentsAddCmd() *cobra.Command {
	var collection, name string
	cmd := &cobra.Command{
		Use:   "add <event key> <file> --collection <name>",
		Short: "Add a file to a clinical event",
		Long: `Add a PDF, a PNG, a JPEG or a plain text file in UTF-8 to a clinical event or to the
result of another examination. "dicom events list" and "dicom results list" print
the keys. The server keeps the name of the file, or the one given with --name.

  mddb-cli dicom attachments add dicom/events/0123456789abcdef blood.pdf -c scans`,
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			if name == "" {
				name = filepath.Base(args[1])
			}
			data, err := os.ReadFile(args[1])
			if err != nil {
				return err
			}
			raw, err := streamImaging(http.MethodPost, "/v1/dicom/attachments/add", func(form *multipart.Writer) error {
				part, err := form.CreateFormFile("file", name)
				if err == nil {
					_, err = part.Write(data)
				}
				return err
			}, [][2]string{{"collection", collection}, {"event", args[0]}, {"name", name}})
			if err != nil {
				return err
			}
			return dicomShow(raw, func(a map[string]any) { fmt.Println(dicomAttachmentLine(a)) })
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the event (required)")
	cmd.Flags().StringVar(&name, "name", "", "Name to keep in place of that of the file")
	_ = cmd.MarkFlagRequired("collection")
	return cmd
}

func newDicomAttachmentsGetCmd() *cobra.Command {
	var collection, output string
	cmd := &cobra.Command{
		Use:   "get <key> --collection <name> --output <file>",
		Short: "Download a file of a clinical event",
		Long: `Download an attachment to a new file. A file that exists is not overwritten.
"dicom events list" prints the keys of the attachments.

  mddb-cli dicom attachments get dicom/events/0123456789abcdef/attachments/0123456789abcdef \
    -c scans -o blood.pdf`,
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error {
			query := url.Values{"collection": {collection}, "key": {args[0]}}
			data, err := streamImaging(http.MethodGet, "/v1/dicom/attachments?"+query.Encode(), nil, nil)
			if err != nil {
				return err
			}
			if err := writeNewFile(output, data); err != nil {
				return err
			}
			fmt.Printf("%s\t%d bytes\n", printable(output), len(data))
			return nil
		},
	}
	cmd.Flags().StringVarP(&collection, "collection", "c", "", "Collection of the event (required)")
	cmd.Flags().StringVarP(&output, "output", "o", "", "File to write (required)")
	_ = cmd.MarkFlagRequired("collection")
	_ = cmd.MarkFlagRequired("output")
	return cmd
}

// streamImaging sends a form, or nothing when file is nil, and returns the answer.
// Unlike askImaging it sets no limit of time: a file takes as long as it takes.
func streamImaging(method, path string, file func(*multipart.Writer) error, fields [][2]string) ([]byte, error) {
	var body bytes.Buffer
	contentType := ""
	if file != nil {
		form := multipart.NewWriter(&body)
		contentType = form.FormDataContentType()
		var err error
		for _, field := range fields {
			err = errors.Join(err, form.WriteField(field[0], field[1]))
		}
		if err = errors.Join(err, file(form), form.Close()); err != nil {
			return nil, err
		}
	}
	answer, err := newClient().DoStream(context.Background(), method, path, contentType, &body)
	if err != nil {
		return nil, imagingError(err)
	}
	defer func() { _ = answer.Close() }()
	return io.ReadAll(answer)
}

// writeNewFile writes a file that only its owner can read, and leaves nothing behind
// when it fails.
func writeNewFile(name string, data []byte) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- the user names it
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = os.Remove(name)
	}
	return err
}

func dicomAttachmentLine(a map[string]any) string {
	return dicomColumns(asString(a["key"]), asString(a["name"]), asString(a["type"]), dicomNumber(a["sizeBytes"])+" bytes")
}
