package backup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
)

const sealedHeader = "cricidev-backup\x01"
const chunkSize = 1 << 20
const archiveIDSize = 16

func backupCipher(encoded string) (cipher.AEAD, error) {
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return nil, errors.New("BACKUP_KEY deve codificar 32 bytes em Base64")
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

type sealedWriter struct {
	out    io.Writer
	aead   cipher.AEAD
	id     [archiveIDSize]byte
	buffer []byte
	index  uint64
}

func newSealedWriter(out io.Writer, aead cipher.AEAD) (*sealedWriter, error) {
	w := &sealedWriter{out: out, aead: aead, buffer: make([]byte, 0, chunkSize)}
	if _, err := rand.Read(w.id[:]); err != nil {
		return nil, err
	}
	if _, err := out.Write(append([]byte(sealedHeader), w.id[:]...)); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *sealedWriter) Write(p []byte) (int, error) {
	for written := 0; ; {
		size := min(len(p), chunkSize-len(w.buffer))
		w.buffer = append(w.buffer, p[:size]...)
		written += size
		p = p[size:]
		if len(w.buffer) == chunkSize {
			if err := w.frame(w.buffer); err != nil {
				return written, err
			}
			w.buffer = w.buffer[:0]
		}
		if len(p) == 0 {
			return written, nil
		}
	}
}

func (w *sealedWriter) Close() error {
	if len(w.buffer) > 0 {
		if err := w.frame(w.buffer); err != nil {
			return err
		}
	}
	return w.frame(nil)
}

func (w *sealedWriter) frame(p []byte) error {
	box := w.aead.Seal(nil, nil, p, frameLabel(w.id, w.index))
	w.index++
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(box)))
	if _, err := w.out.Write(size[:]); err != nil {
		return err
	}
	_, err := w.out.Write(box)
	return err
}

func frameLabel(id [archiveIDSize]byte, index uint64) []byte {
	label := append([]byte(sealedHeader), id[:]...)
	return binary.BigEndian.AppendUint64(label, index)
}

type sealedReader struct {
	in     io.Reader
	aead   cipher.AEAD
	id     [archiveIDSize]byte
	buffer []byte
	index  uint64
	ended  bool
}

func newSealedReader(in io.Reader, aead cipher.AEAD) (*sealedReader, error) {
	header := make([]byte, len(sealedHeader))
	if _, err := io.ReadFull(in, header); err != nil || string(header) != sealedHeader {
		return nil, errors.New("formato de backup inválido")
	}
	r := &sealedReader{in: in, aead: aead}
	if _, err := io.ReadFull(in, r.id[:]); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *sealedReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.ended {
		return 0, io.EOF
	}
	if len(r.buffer) == 0 {
		var size [4]byte
		if _, err := io.ReadFull(r.in, size[:]); err != nil {
			return 0, io.ErrUnexpectedEOF
		}
		length := int(binary.BigEndian.Uint32(size[:]))
		if length < r.aead.Overhead() || length > chunkSize+r.aead.Overhead() {
			return 0, errors.New("bloco cifrado inválido")
		}
		box := make([]byte, length)
		if _, err := io.ReadFull(r.in, box); err != nil {
			return 0, io.ErrUnexpectedEOF
		}
		plain, err := r.aead.Open(box[:0], nil, box, frameLabel(r.id, r.index))
		if err != nil {
			return 0, errors.New("falha de autenticação do backup")
		}
		r.index++
		if len(plain) == 0 {
			if _, err := io.ReadFull(r.in, size[:1]); err != io.EOF {
				return 0, errors.New("dados após o fim do backup")
			}
			r.ended = true
			return 0, io.EOF
		}
		r.buffer = plain
	}
	n := copy(p, r.buffer)
	r.buffer = r.buffer[n:]
	return n, nil
}
