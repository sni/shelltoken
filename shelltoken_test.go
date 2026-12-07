package shelltoken_test

import (
	"testing"

	"github.com/sni/shelltoken"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitLinux(t *testing.T) {
	tests := []struct {
		in  string
		res []string
	}{
		{"", []string{""}},
		{" a", []string{"a"}},
		{" a ", []string{"a"}},
		{"a bc d", []string{"a", "bc", "d"}},
		{"a 'bc' d", []string{"a", "bc", "d"}},
		{"a 'b c' d", []string{"a", "b c", "d"}},
		{`a "b'c" d`, []string{"a", `b'c`, "d"}},
		{`a 'b""c' d`, []string{"a", `b""c`, "d"}},
		{`a  """b""" '' ''c'' ''d'' ee""ee f' 'f '" "' "' ''"`, []string{`a`, `b`, ``, `c`, `d`, `eeee`, `f f`, `" "`, `' ''`}},
		{`"\'"`, []string{`\'`}},
		{`"\"'"`, []string{`"'`}},
		{`\'`, []string{`'`}},
		{`\"`, []string{`"`}},
		{`'"\a"'`, []string{`"\a"`}},
		{`\ a`, []string{` a`}},
		{`echo a\ `, []string{"echo", "a "}},
		{"echo a\u00a0", []string{"echo", "a\u00a0"}},
		{"echo \"ab\\\ncd\"", []string{"echo", "abcd"}},
		{`"\\\\ a"`, []string{`\\ a`}},
		{`'\\\\ a'`, []string{`\\\\ a`}},
		{"/bin/sh -c 'echo a b c '", []string{"/bin/sh", "-c", "echo a b c "}},
		{"cmd.exe /c '`foo`'", []string{"cmd.exe", "/c", "`foo`"}},
		{"", []string{""}},
	}

	for i, tst := range tests {
		env, argv, err := shelltoken.SplitLinux(tst.in)
		require.NoErrorf(t, err, "error while parsing tst %d: %s", i, tst.in)
		assert.Equalf(t, tst.res, argv, "Tokenize: %v -> %v", tst.in, argv)
		assert.Emptyf(t, env, "no env")
	}
}

func TestSplitLinuxEnv(t *testing.T) {
	tests := []struct {
		in  string
		env []string
		arg []string
	}{
		{"test", []string{}, []string{"test"}},
		{"test arg1 arg2", []string{}, []string{"test", "arg1", "arg2"}},
		{"./test", []string{}, []string{"./test"}},
		{"./blah/test", []string{}, []string{"./blah/test"}},
		{"/blah/test arg1 arg2", []string{}, []string{"/blah/test", "arg1", "arg2"}},
		{"./test arg1 arg2", []string{}, []string{"./test", "arg1", "arg2"}},
		{"ENV1=1 ENV2=2 /blah/test", []string{"ENV1=1", "ENV2=2"}, []string{"/blah/test"}},
		{"ENV1=1 ENV2=2 ./test", []string{"ENV1=1", "ENV2=2"}, []string{"./test"}},
		{"ENV1=1 ENV2=2 ./test arg1 arg2", []string{"ENV1=1", "ENV2=2"}, []string{"./test", "arg1", "arg2"}},
		{`ENV1="1 2 3" ENV2='2' ./test arg1 arg2`, []string{"ENV1=1 2 3", "ENV2=2"}, []string{"./test", "arg1", "arg2"}},
		{`PATH=test:PATH LD_LIB=... pwd/test`, []string{"PATH=test:PATH", "LD_LIB=..."}, []string{"pwd/test"}},
		{"/python /tmp/file1 args1", []string{}, []string{"/python", "/tmp/file1", "args1"}},
		{"lib/negate /bin/python3 /tmp/file1 args1", []string{}, []string{"lib/negate", "/bin/python3", "/tmp/file1", "args1"}},
		{`ENV1="1 2 3" ENV2='2' ./test arg1 -P 'm1|m2'`, []string{"ENV1=1 2 3", "ENV2=2"}, []string{"./test", "arg1", "-P", "m1|m2"}},
		{"ENV1=1", []string{"ENV1=1"}, []string{""}},
		{"ENV1=1 ENV2=2", []string{"ENV1=1", "ENV2=2"}, []string{""}},
		{"", []string{}, []string{""}},
		{"/opt/a=b/check_foo", []string{}, []string{"/opt/a=b/check_foo"}},
		{"=1 cmd", []string{}, []string{"=1", "cmd"}},
		{"1A=1 cmd", []string{}, []string{"1A=1", "cmd"}},
		{"A-B=1 cmd", []string{}, []string{"A-B=1", "cmd"}},
		{"_a1=1 cmd", []string{"_a1=1"}, []string{"cmd"}},
		{`"A=B" tool`, []string{}, []string{"A=B", "tool"}},
		{`X=1 A\=B tool`, []string{"X=1"}, []string{"A=B", "tool"}},
		{`A""=B tool`, []string{}, []string{"A=B", "tool"}},
		{"A\\\nB=\"C D\" tool", []string{"AB=C D"}, []string{"tool"}},
	}

	for _, tst := range tests {
		env, argv, err := shelltoken.SplitLinux(tst.in)
		require.NoErrorf(t, err, "error while parsing: %s", tst.in)
		assert.Equalf(t, tst.arg, argv, "Tokenize: %v -> %v", tst.in, argv)
		assert.Equalf(t, tst.env, env, "Tokenize env: %v -> %v", tst.in, env)
	}
}

func TestSplitLinuxErrors(t *testing.T) {
	tests := []struct {
		in  string
		err string
	}{
		{"test 'arg1 arg2", "unbalanced quotes"},
		{`test "arg1 arg2`, "unbalanced quotes"},
		{`test "arg1\`, "unbalanced quotes"},
		{`test "\`, "unbalanced quotes"},
		{`test 'a\`, "unbalanced quotes"},
		{`test a\`, "trailing backslash"},
	}

	for _, tst := range tests {
		env, argv, err := shelltoken.SplitLinux(tst.in)
		require.Errorf(t, err, "expected error for %s: %s", tst.in, tst.err)
		assert.Contains(t, err.Error(), tst.err)
		assert.Nil(t, argv, "argv is nil")
		assert.Nil(t, env, "argv is nil")
	}
}

func TestSplitLinuxInvalidUTF8(t *testing.T) {
	tests := []struct {
		in  string
		res []string
	}{
		{"test M\xfcller", []string{"test", "M\xfcller"}},
		{"test 'Gr\xfc\xdfe' \"a\xe4\"", []string{"test", "Gr\xfc\xdfe", "a\xe4"}},
		{"test '\x81'\"\\\\\"'' \xa5", []string{"test", "\x81\\", "\xa5"}},
		{"test Grüße \uFFFD", []string{"test", "Grüße", "\uFFFD"}},
	}

	for _, tst := range tests {
		_, argv, err := shelltoken.SplitLinux(tst.in)
		require.NoErrorf(t, err, "parse failed for %q", tst.in)
		assert.Equalf(t, tst.res, argv, "parsing: %q", tst.in)
	}
}

func TestSplitLinuxShellCharacters(t *testing.T) {
	tests := []struct {
		in    string
		shell bool
	}{
		{"test 'arg1 arg2'", false},
		{"test '$(ls)'", false},
		{`test "$(ls)"`, true},
		{"test `ls`", true},
		{"test '`ls`'", false},
		{`test "test"$(ls)`, true},
		{`test "test"$(ls)'test'`, true},
		{"test 2>&1", true},
		{"ls ~", true},
		{"ls *.txt", true},
		{"./test arg1 -P 'm1|m2';", true},
		{"ENV='test' test 2>&1", true},
		{"ls\nrm x", true},
		{"ls\n", true},
		{"ls #x", true},
		{"ls a#x", false},
		{"ls 'a\nb' \"#\"", false},
		{`echo \;`, false},
		{`echo a\\b`, false},
		{`echo "\$HOME"`, false},
		{`echo '\'`, false},
	}

	shellError := &shelltoken.ShellCharactersFoundError{Pos: -1}

	for _, tst := range tests {
		_, _, err := shelltoken.SplitLinux(tst.in)
		if tst.shell {
			assert.ErrorAsf(t, err, &shellError, "parse returned shell error: %s -> %v", tst.in, tst.shell)
		} else {
			assert.NoErrorf(t, err, "parse returned shell error: %s -> %v", tst.in, tst.shell)
		}
	}
}

func TestSplitIgnoreShell(t *testing.T) {
	tests := []struct {
		in  string
		res []string
	}{
		{`PATH=test:$PATH LD_LIB=... $(pwd)/test`, []string{"PATH=test:$PATH", "LD_LIB=...", "$(pwd)/test"}},
		{`\\ a`, []string{`\`, `a`}},
		{`\\\ a`, []string{`\ a`}},
		{`\\\\ a`, []string{`\\`, `a`}},
		{`test test`, []string{`test`, `test`}},
	}

	for _, tst := range tests {
		argv, err := shelltoken.SplitQuotes(tst.in, shelltoken.Whitespace)
		require.NoErrorf(t, err, "error while parsing: %s", tst.in)
		assert.Equalf(t, tst.res, argv, "Tokenize: %v -> %v", tst.in, argv)
	}
}

func TestSplitKeepAll(t *testing.T) {
	tests := []struct {
		in  string
		res []string
	}{
		{`test test`, []string{`test`, ` `, `test`}},
		{`"test test"`, []string{`"test test"`}},
		{`'test test'`, []string{`'test test'`}},
		{`"test ' test"`, []string{`"test ' test"`}},
		{`'test " test'`, []string{`'test " test'`}},
	}

	for _, tst := range tests {
		argv, err := shelltoken.SplitQuotes(tst.in, shelltoken.Whitespace, shelltoken.SplitKeepAll)
		require.NoErrorf(t, err, "error while parsing: %s", tst.in)
		assert.Equalf(t, tst.res, argv, "Tokenize: %v -> %v", tst.in, argv)
	}
}

func TestSplitWindows(t *testing.T) {
	tests := []struct {
		in  string
		res []string
	}{
		{`c:\"Program Files"\/crap\bs.exe`, []string{`c:\Program Files\/crap\bs.exe`}},
		{`Write-Host "\test"`, []string{`Write-Host`, `\test`}},
		{`Write-Host \\test`, []string{`Write-Host`, `\\test`}},
		{"tool a\u00a0", []string{"tool", "a\u00a0"}},
		{"", []string{""}},
	}

	for _, tst := range tests {
		env, argv, err := shelltoken.SplitWindows(tst.in)
		require.NoErrorf(t, err, "error while parsing: %s", tst.in)
		assert.Equalf(t, tst.res, argv, "Tokenize: %v -> %v", tst.in, argv)
		assert.Emptyf(t, env, "no env")
	}
}

func TestSplitQuotes(t *testing.T) {
	tests := []struct {
		in  string
		res []string
	}{
		{"", []string{}},
		{" a", []string{" ", "a"}},
		{"'test'", []string{"'test'"}},
		{`'\test'`, []string{`'\test'`}},
		{`'te' 'st'`, []string{`'te'`, ` `, `'st'`}},
	}

	for _, tst := range tests {
		argv, err := shelltoken.SplitQuotes(tst.in, shelltoken.Whitespace, shelltoken.SplitKeepBackslashes|shelltoken.SplitKeepQuotes|shelltoken.SplitKeepSeparator)
		require.NoErrorf(t, err, "error while parsing: %s", tst.in)
		assert.Equalf(t, tst.res, argv, "Tokenize: %v -> %v", tst.in, argv)
	}
}

func TestSplitQuotesAny(t *testing.T) {
	tests := []struct {
		in  string
		res []string
	}{
		{"ls | grep -v ; echo ';'", []string{"ls ", "|", " grep -v ", ";", " echo ';'"}},
	}

	for _, tst := range tests {
		argv, err := shelltoken.SplitQuotes(tst.in, `;|`, shelltoken.SplitKeepBackslashes|shelltoken.SplitKeepQuotes|shelltoken.SplitKeepSeparator)
		require.NoErrorf(t, err, "error while parsing: %s", tst.in)
		assert.Equalf(t, tst.res, argv, "Tokenize: %v -> %v", tst.in, argv)
	}
}

func TestExtractEnvFromArgv(t *testing.T) {
	env, args := shelltoken.ExtractEnvFromArgv([]string{"A=1", "B=2", "cmd", "C=3"})
	assert.Equal(t, []string{"A=1", "B=2"}, env)
	assert.Equal(t, []string{"cmd", "C=3"}, args)

	env, args = shelltoken.ExtractEnvFromArgv([]string{"A=1"})
	assert.Equal(t, []string{"A=1"}, env)
	assert.Empty(t, args)

	env, args = shelltoken.ExtractEnvFromArgv(nil)
	assert.Empty(t, env)
	assert.Empty(t, args)
}

func TestSplitWindowsEnvOnly(t *testing.T) {
	env, argv, err := shelltoken.SplitWindows("A=1")
	require.NoError(t, err)
	assert.Equal(t, []string{"A=1"}, env)
	assert.Equal(t, []string{""}, argv)
}

func TestSplitLinuxEscapes(t *testing.T) {
	_, argv, err := shelltoken.SplitLinux(`echo '\' "\$A" \; ls\
-l`)
	require.NoError(t, err)
	assert.Equal(t, []string{"echo", `\`, "$A", ";", "ls-l"}, argv)
}

func TestSplitLinuxEnvNoOverwrite(t *testing.T) {
	env, argv, err := shelltoken.SplitLinux("A=1 ls -l")
	require.NoError(t, err)

	_ = append(env, "B=2")

	assert.Equal(t, []string{"ls", "-l"}, argv)

	env, argv, err = shelltoken.SplitLinux("A=1")
	require.NoError(t, err)

	_ = append(env, "B=2")

	assert.Equal(t, []string{""}, argv)
}

func TestSplitLinuxEnvQuoting(t *testing.T) {
	tests := []struct {
		in  string
		env []string
		arg []string
	}{
		{`A="x y" ls`, []string{"A=x y"}, []string{"ls"}},
		{`"A=1" ls`, []string{}, []string{"A=1", "ls"}},
		{`A=1\ 2 ls`, []string{"A=1 2"}, []string{"ls"}},
		{`A=1 "B=2" ls`, []string{"A=1"}, []string{"B=2", "ls"}},
	}

	for _, tst := range tests {
		env, argv, err := shelltoken.SplitLinux(tst.in)
		require.NoError(t, err, tst.in)
		assert.Equal(t, tst.env, env, tst.in)
		assert.Equal(t, tst.arg, argv, tst.in)
	}
}

func TestSplitContinueOnShellCharacters(t *testing.T) {
	argv, err := shelltoken.SplitQuotes("a | b", shelltoken.Whitespace, shelltoken.SplitContinueOnShellCharacters)

	var shellErr *shelltoken.ShellCharactersFoundError

	require.ErrorAs(t, err, &shellErr)
	assert.Equal(t, 2, shellErr.Pos)
	assert.Equal(t, []string{"a", "|", "b"}, argv)
}

func TestSplitQuotesErrorTypes(t *testing.T) {
	_, err := shelltoken.SplitQuotes(`a "b`, shelltoken.Whitespace)
	require.ErrorAs(t, err, new(*shelltoken.UnbalancedQuotesError))

	_, err = shelltoken.SplitQuotes(`a b\`, shelltoken.Whitespace)
	require.ErrorAs(t, err, new(*shelltoken.TrailingBackslashError))
}
