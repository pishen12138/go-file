package backupartifact

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
)

const (
	applicationPayloadSchema       = "GFP_APPLICATION_BACKUP_PAYLOAD_V1"
	applicationPayloadChunkBytes   = 1 << 20
	applicationPayloadMinimumBytes = 577
)

const applicationPayloadContract = "contract=GFP_APPLICATION_BACKUP_PAYLOAD_CONTRACT_V1\n" +
	"contract-bytes=ASCII:no-BOM:LF-lines:final-LF\n" +
	"payload-schema=GFP_APPLICATION_BACKUP_PAYLOAD_V1\n" +
	"integer-encoding=unsigned-big-endian\n" +
	"escape-notation=backslash-n-means-one-line-feed-octet\n" +
	"octet-notation=two-lowercase-hex-digits-for-one-octet\n" +
	"magic=GFP_APPLICATION_BACKUP_PAYLOAD_V1\\n\n" +
	"minimum-encoded-size=577\n" +
	"maximum-encoded-size=1099511627776\n" +
	"chunk-size=1048576\n" +
	"stream=magic:member-0:member-1:member-2:member-3:member-4:member-5:member-6:member-7:global-end:EOF\n" +
	"member-0=mysql.sql\n" +
	"member-1=app-data.tar\n" +
	"member-2=secrets.tar\n" +
	"member-3=mysql-tls.tar\n" +
	"member-4=deploy-config.tar\n" +
	"member-5=environment.env\n" +
	"member-6=images.txt\n" +
	"member-7=bind-files.txt\n" +
	"member-name-encoding=ASCII\n" +
	"member-grammar=member-begin:zero-or-more-member-chunk:member-end\n" +
	"member-begin=01:uint8-ordinal:uint8-name-length:name\n" +
	"member-begin-rules=ordinal-fixed-by-stream:name-length-exact:name-exact\n" +
	"member-chunk=02:uint8-ordinal:uint32-sequence:uint32-length:data\n" +
	"member-chunk-rules=ordinal-fixed-by-stream:sequence-starts-0:sequence-increments-1:length-1..1048576:each-nonfinal-chunk-length-1048576\n" +
	"empty-member=zero-chunks:chunk-count-0:size-0:sha256-e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855\n" +
	"member-end=03:uint8-ordinal:uint32-chunk-count:uint64-size:sha256-32\n" +
	"member-end-rules=ordinal-fixed-by-stream:chunk-count-exact:size-exact:sha256-over-member-data\n" +
	"global-end=04:uint8-member-count:uint64-member-data-size:uint64-encoded-size:manifest-sha256-32\n" +
	"global-end-rules=exactly-once:member-count-8:member-data-size-sum-exact:encoded-size-includes-magic-all-frames-and-global-end-and-equals-stream-size\n" +
	"manifest-domain=gfp:application-backup-payload-manifest:v1\\n\n" +
	"manifest-entry=name:00:uint64-size:sha256-32\n" +
	"manifest-rules=one-entry-per-member-in-fixed-stream-order:sha256-over-domain-and-all-entries\n" +
	"sha256-encoding=32-raw-octets\n" +
	"payload-size=complete-encoded-stream-octet-count\n" +
	"payload-sha256=sha256-over-complete-encoded-stream\n" +
	"closed-world-rule=unknown-duplicate-missing-out-of-order-or-additional-member-or-frame-rejected\n" +
	"trailing-rule=global-end-followed-by-exact-EOF:no-extension-frames:no-trailing-octets\n"

const (
	payloadFrameMemberBegin byte = 0x01
	payloadFrameChunk       byte = 0x02
	payloadFrameMemberEnd   byte = 0x03
	payloadFrameGlobalEnd   byte = 0x04

	payloadGlobalEndBytes = 1 + 1 + 8 + 8 + sha256.Size
)

var applicationPayloadMagic = []byte(applicationPayloadSchema + "\n")

var applicationPayloadMemberNames = [...]string{
	"mysql.sql",
	"app-data.tar",
	"secrets.tar",
	"mysql-tls.tar",
	"deploy-config.tar",
	"environment.env",
	"images.txt",
	"bind-files.txt",
}

type applicationPayloadMember struct {
	Name   string
	Reader io.Reader
}

type applicationPayloadMemberSummary struct {
	Name   string
	SHA256 string
	Size   uint64
}

type applicationPayloadSummary struct {
	Members []applicationPayloadMemberSummary
	SHA256  string
	Size    uint64
}

// ApplicationPayloadSources fixes the application backup members and their
// order at the type boundary. Readers are consumed exactly once.
type ApplicationPayloadSources struct {
	MySQLSQL        io.Reader
	AppDataTar      io.Reader
	SecretsTar      io.Reader
	MySQLTLSTar     io.Reader
	DeployConfigTar io.Reader
	EnvironmentEnv  io.Reader
	ImagesTXT       io.Reader
	BindFilesTXT    io.Reader
}

type ApplicationPayloadMeasurement struct {
	SHA256 string
	Size   uint64
}

func applicationPayloadNames() []string {
	names := make([]string, len(applicationPayloadMemberNames))
	copy(names, applicationPayloadMemberNames[:])
	return names
}

func ApplicationPayloadContractSHA256() string {
	digest := sha256.Sum256([]byte(applicationPayloadContract))
	return hex.EncodeToString(digest[:])
}

func MeasureApplicationPayload(ctx context.Context, sources ApplicationPayloadSources) (ApplicationPayloadMeasurement, error) {
	members, err := applicationPayloadMembers(sources)
	if err != nil {
		return ApplicationPayloadMeasurement{}, err
	}
	summary, err := streamApplicationPayload(ctx, io.Discard, members)
	if err != nil {
		return ApplicationPayloadMeasurement{}, err
	}
	return ApplicationPayloadMeasurement{SHA256: summary.SHA256, Size: summary.Size}, nil
}

func applicationPayloadMembers(sources ApplicationPayloadSources) ([]applicationPayloadMember, error) {
	members := []applicationPayloadMember{
		{Name: "mysql.sql", Reader: sources.MySQLSQL},
		{Name: "app-data.tar", Reader: sources.AppDataTar},
		{Name: "secrets.tar", Reader: sources.SecretsTar},
		{Name: "mysql-tls.tar", Reader: sources.MySQLTLSTar},
		{Name: "deploy-config.tar", Reader: sources.DeployConfigTar},
		{Name: "environment.env", Reader: sources.EnvironmentEnv},
		{Name: "images.txt", Reader: sources.ImagesTXT},
		{Name: "bind-files.txt", Reader: sources.BindFilesTXT},
	}
	for index, member := range members {
		if member.Reader == nil || member.Name != applicationPayloadMemberNames[index] {
			return nil, ErrInvalidPayload
		}
	}
	return members, nil
}

func streamApplicationPayload(ctx context.Context, destination io.Writer, members []applicationPayloadMember) (applicationPayloadSummary, error) {
	if ctx == nil || destination == nil || len(members) != len(applicationPayloadMemberNames) {
		return applicationPayloadSummary{}, ErrInvalidPayload
	}
	if err := ctx.Err(); err != nil {
		return applicationPayloadSummary{}, err
	}
	for index, expected := range applicationPayloadMemberNames {
		if members[index].Name != expected || members[index].Reader == nil {
			return applicationPayloadSummary{}, ErrInvalidPayload
		}
	}

	output := &applicationPayloadWriter{destination: destination, digest: sha256.New()}
	if err := output.write(applicationPayloadMagic); err != nil {
		return applicationPayloadSummary{}, err
	}

	summary := applicationPayloadSummary{Members: make([]applicationPayloadMemberSummary, 0, len(members))}
	chunk := make([]byte, applicationPayloadChunkBytes)
	var memberDataSize uint64
	for index, member := range members {
		if err := ctx.Err(); err != nil {
			return applicationPayloadSummary{}, err
		}
		if err := writePayloadMemberBegin(output, index, member.Name); err != nil {
			return applicationPayloadSummary{}, err
		}

		memberDigest := sha256.New()
		var memberSize uint64
		var sequence uint32
		for {
			if err := ctx.Err(); err != nil {
				return applicationPayloadSummary{}, err
			}
			count, err := io.ReadFull(contextReader{ctx: ctx, reader: member.Reader}, chunk)
			if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
				return applicationPayloadSummary{}, fmt.Errorf("read application payload member: %w", err)
			}
			if count > 0 {
				if memberSize > maxArtifactPayloadBytes-uint64(count) || memberDataSize > maxArtifactPayloadBytes-uint64(count) {
					return applicationPayloadSummary{}, ErrInvalidPayload
				}
				if err := writePayloadChunk(output, index, sequence, chunk[:count]); err != nil {
					return applicationPayloadSummary{}, err
				}
				_, _ = memberDigest.Write(chunk[:count])
				memberSize += uint64(count)
				memberDataSize += uint64(count)
				sequence++
			}
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
		}

		memberHash := memberDigest.Sum(nil)
		if err := writePayloadMemberEnd(output, index, sequence, memberSize, memberHash); err != nil {
			return applicationPayloadSummary{}, err
		}
		summary.Members = append(summary.Members, applicationPayloadMemberSummary{
			Name: member.Name, SHA256: hex.EncodeToString(memberHash), Size: memberSize,
		})
	}

	manifestDigest := applicationPayloadManifestDigest(summary.Members)
	encodedSize := output.size + payloadGlobalEndBytes
	if err := writePayloadGlobalEnd(output, memberDataSize, encodedSize, manifestDigest); err != nil {
		return applicationPayloadSummary{}, err
	}
	if output.size != encodedSize {
		return applicationPayloadSummary{}, ErrInvalidPayload
	}
	summary.SHA256 = hex.EncodeToString(output.digest.Sum(nil))
	summary.Size = output.size
	return summary, nil
}

func validateApplicationPayload(ctx context.Context, source io.Reader) (applicationPayloadSummary, error) {
	if ctx == nil || source == nil {
		return applicationPayloadSummary{}, ErrInvalidPayload
	}
	if err := ctx.Err(); err != nil {
		return applicationPayloadSummary{}, err
	}
	input := &applicationPayloadReader{source: contextReader{ctx: ctx, reader: source}, digest: sha256.New()}
	magic := make([]byte, len(applicationPayloadMagic))
	if err := input.readFull(magic); err != nil || string(magic) != string(applicationPayloadMagic) {
		return applicationPayloadSummary{}, invalidPayload(err)
	}

	summary := applicationPayloadSummary{Members: make([]applicationPayloadMemberSummary, 0, len(applicationPayloadMemberNames))}
	chunk := make([]byte, applicationPayloadChunkBytes)
	var memberDataSize uint64
	for index, expectedName := range applicationPayloadMemberNames {
		if err := ctx.Err(); err != nil {
			return applicationPayloadSummary{}, err
		}
		if err := readPayloadMemberBegin(input, index, expectedName); err != nil {
			return applicationPayloadSummary{}, err
		}

		memberDigest := sha256.New()
		var memberSize uint64
		var sequence uint32
		shortChunk := false
		for {
			if err := ctx.Err(); err != nil {
				return applicationPayloadSummary{}, err
			}
			frameType, err := input.readByte()
			if err != nil {
				return applicationPayloadSummary{}, invalidPayload(err)
			}
			switch frameType {
			case payloadFrameChunk:
				if shortChunk {
					return applicationPayloadSummary{}, ErrInvalidPayload
				}
				count, err := readPayloadChunkHeader(input, index, sequence)
				if err != nil {
					return applicationPayloadSummary{}, err
				}
				if memberSize > maxArtifactPayloadBytes-uint64(count) || memberDataSize > maxArtifactPayloadBytes-uint64(count) {
					return applicationPayloadSummary{}, ErrInvalidPayload
				}
				if err := input.readFull(chunk[:count]); err != nil {
					return applicationPayloadSummary{}, invalidPayload(err)
				}
				_, _ = memberDigest.Write(chunk[:count])
				memberSize += uint64(count)
				memberDataSize += uint64(count)
				sequence++
				shortChunk = count < applicationPayloadChunkBytes
			case payloadFrameMemberEnd:
				memberHash := memberDigest.Sum(nil)
				if err := readPayloadMemberEnd(input, index, sequence, memberSize, memberHash); err != nil {
					return applicationPayloadSummary{}, err
				}
				summary.Members = append(summary.Members, applicationPayloadMemberSummary{
					Name: expectedName, SHA256: hex.EncodeToString(memberHash), Size: memberSize,
				})
				goto memberComplete
			default:
				return applicationPayloadSummary{}, ErrInvalidPayload
			}
		}
	memberComplete:
	}

	manifestDigest := applicationPayloadManifestDigest(summary.Members)
	if err := readPayloadGlobalEnd(input, memberDataSize, manifestDigest); err != nil {
		return applicationPayloadSummary{}, err
	}
	if err := input.requireEOF(); err != nil {
		return applicationPayloadSummary{}, err
	}
	summary.SHA256 = hex.EncodeToString(input.digest.Sum(nil))
	summary.Size = input.size
	return summary, nil
}

type applicationPayloadWriter struct {
	destination io.Writer
	digest      hash.Hash
	size        uint64
}

func (writer *applicationPayloadWriter) write(value []byte) error {
	if writer.size > maxArtifactPayloadBytes || uint64(len(value)) > maxArtifactPayloadBytes-writer.size {
		return ErrInvalidPayload
	}
	written, err := writer.destination.Write(value)
	if written < 0 || written > len(value) {
		return io.ErrShortWrite
	}
	if written > 0 {
		_, _ = writer.digest.Write(value[:written])
		writer.size += uint64(written)
	}
	if err != nil {
		return fmt.Errorf("write application payload: %w", err)
	}
	if written != len(value) {
		return io.ErrShortWrite
	}
	return nil
}

type applicationPayloadReader struct {
	source io.Reader
	digest hash.Hash
	size   uint64
}

func (reader *applicationPayloadReader) readFull(value []byte) error {
	if reader.size > maxArtifactPayloadBytes || uint64(len(value)) > maxArtifactPayloadBytes-reader.size {
		return ErrInvalidPayload
	}
	read, err := io.ReadFull(reader.source, value)
	if read > 0 {
		_, _ = reader.digest.Write(value[:read])
		reader.size += uint64(read)
	}
	return err
}

func (reader *applicationPayloadReader) readByte() (byte, error) {
	var value [1]byte
	if err := reader.readFull(value[:]); err != nil {
		return 0, err
	}
	return value[0], nil
}

func (reader *applicationPayloadReader) requireEOF() error {
	var trailing [1]byte
	read, err := reader.source.Read(trailing[:])
	if read != 0 || err == nil {
		return ErrInvalidPayload
	}
	if !errors.Is(err, io.EOF) {
		return fmt.Errorf("read application payload EOF: %w", err)
	}
	return nil
}

func writePayloadMemberBegin(output *applicationPayloadWriter, index int, name string) error {
	if len(name) > 255 || index > 255 {
		return ErrInvalidPayload
	}
	record := make([]byte, 3+len(name))
	record[0] = payloadFrameMemberBegin
	record[1] = byte(index)
	record[2] = byte(len(name))
	copy(record[3:], name)
	return output.write(record)
}

func writePayloadChunk(output *applicationPayloadWriter, index int, sequence uint32, data []byte) error {
	if len(data) == 0 || len(data) > applicationPayloadChunkBytes || index > 255 {
		return ErrInvalidPayload
	}
	var header [10]byte
	header[0] = payloadFrameChunk
	header[1] = byte(index)
	binary.BigEndian.PutUint32(header[2:6], sequence)
	binary.BigEndian.PutUint32(header[6:10], uint32(len(data)))
	if err := output.write(header[:]); err != nil {
		return err
	}
	return output.write(data)
}

func writePayloadMemberEnd(output *applicationPayloadWriter, index int, chunks uint32, size uint64, digest []byte) error {
	if len(digest) != sha256.Size || index > 255 {
		return ErrInvalidPayload
	}
	var record [1 + 1 + 4 + 8 + sha256.Size]byte
	record[0] = payloadFrameMemberEnd
	record[1] = byte(index)
	binary.BigEndian.PutUint32(record[2:6], chunks)
	binary.BigEndian.PutUint64(record[6:14], size)
	copy(record[14:], digest)
	return output.write(record[:])
}

func writePayloadGlobalEnd(output *applicationPayloadWriter, memberDataSize, encodedSize uint64, manifestDigest []byte) error {
	if len(manifestDigest) != sha256.Size {
		return ErrInvalidPayload
	}
	var record [payloadGlobalEndBytes]byte
	record[0] = payloadFrameGlobalEnd
	record[1] = byte(len(applicationPayloadMemberNames))
	binary.BigEndian.PutUint64(record[2:10], memberDataSize)
	binary.BigEndian.PutUint64(record[10:18], encodedSize)
	copy(record[18:], manifestDigest)
	return output.write(record[:])
}

func readPayloadMemberBegin(input *applicationPayloadReader, index int, expectedName string) error {
	var header [3]byte
	if err := input.readFull(header[:]); err != nil {
		return invalidPayload(err)
	}
	if header[0] != payloadFrameMemberBegin || header[1] != byte(index) || int(header[2]) != len(expectedName) {
		return ErrInvalidPayload
	}
	name := make([]byte, len(expectedName))
	if err := input.readFull(name); err != nil || string(name) != expectedName {
		return invalidPayload(err)
	}
	return nil
}

func readPayloadChunkHeader(input *applicationPayloadReader, index int, sequence uint32) (int, error) {
	var header [9]byte
	if err := input.readFull(header[:]); err != nil {
		return 0, invalidPayload(err)
	}
	count := binary.BigEndian.Uint32(header[5:9])
	if header[0] != byte(index) || binary.BigEndian.Uint32(header[1:5]) != sequence || count == 0 || count > applicationPayloadChunkBytes {
		return 0, ErrInvalidPayload
	}
	return int(count), nil
}

func readPayloadMemberEnd(input *applicationPayloadReader, index int, chunks uint32, size uint64, digest []byte) error {
	var record [1 + 4 + 8 + sha256.Size]byte
	if err := input.readFull(record[:]); err != nil {
		return invalidPayload(err)
	}
	if record[0] != byte(index) || binary.BigEndian.Uint32(record[1:5]) != chunks || binary.BigEndian.Uint64(record[5:13]) != size || !equalBytes(record[13:], digest) {
		return ErrInvalidPayload
	}
	return nil
}

func readPayloadGlobalEnd(input *applicationPayloadReader, memberDataSize uint64, manifestDigest []byte) error {
	var record [payloadGlobalEndBytes]byte
	if err := input.readFull(record[:]); err != nil {
		return invalidPayload(err)
	}
	if record[0] != payloadFrameGlobalEnd || record[1] != byte(len(applicationPayloadMemberNames)) ||
		binary.BigEndian.Uint64(record[2:10]) != memberDataSize || binary.BigEndian.Uint64(record[10:18]) != input.size ||
		!equalBytes(record[18:], manifestDigest) {
		return ErrInvalidPayload
	}
	return nil
}

func applicationPayloadManifestDigest(members []applicationPayloadMemberSummary) []byte {
	digest := sha256.New()
	_, _ = digest.Write([]byte("gfp:application-backup-payload-manifest:v1\n"))
	var size [8]byte
	for _, member := range members {
		_, _ = digest.Write([]byte(member.Name))
		_, _ = digest.Write([]byte{0})
		binary.BigEndian.PutUint64(size[:], member.Size)
		_, _ = digest.Write(size[:])
		decoded, err := hex.DecodeString(member.SHA256)
		if err != nil || len(decoded) != sha256.Size {
			return nil
		}
		_, _ = digest.Write(decoded)
	}
	return digest.Sum(nil)
}

func invalidPayload(err error) error {
	if err == nil || errors.Is(err, ErrInvalidPayload) {
		return ErrInvalidPayload
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrInvalidPayload
	}
	return fmt.Errorf("read application payload: %w", err)
}
