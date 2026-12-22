package guest

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckNoLinks_RefusesAFolderTheKernelFollowsLinksIn(t *testing.T) {
	require.NoError(t, checkNoLinks(nil))
	require.ErrorContains(t, checkNoLinks([]string{t.TempDir()}), "the kernel would follow a link")
	require.Error(t, checkNoLinks([]string{t.TempDir() + "/gone"}))
}
