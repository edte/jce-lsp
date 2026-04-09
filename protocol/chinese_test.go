package protocol

import (
	"testing"

	protocol "github.com/tliron/glsp/protocol_3_16"
)

func TestSemanticTokens_ChineseComment(t *testing.T) {
	h := NewHandler()

	content := `    struct GetuiLBSEventReq
    {
        0 optional string appId;                            // 个推应用appid
        1 optional string id;                               // 个推设备ID
    };`

	h.Project.OpenDocument("file:///test.jce", content, 1)

	result, err := h.semanticTokensFull(nil, &protocol.SemanticTokensParams{
		TextDocument: protocol.TextDocumentIdentifier{URI: "file:///test.jce"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Decode and print all tokens to find the misalignment
	var absLine, absCol uint32
	for i := 0; i < len(result.Data); i += 5 {
		deltaLine := result.Data[i]
		deltaCol := result.Data[i+1]
		length := result.Data[i+2]
		tokenType := result.Data[i+3]

		if deltaLine > 0 {
			absLine += deltaLine
			absCol = deltaCol
		} else {
			absCol += deltaCol
		}

		typeName := "?"
		if int(tokenType) < len(semanticTokenTypes) {
			typeName = semanticTokenTypes[tokenType]
		}

		t.Logf("Token[%2d]: line=%d col=%d len=%d type=%s",
			i/5, absLine, absCol, length, typeName)
	}
}
