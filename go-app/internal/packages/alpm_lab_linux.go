//go:build linux && cgo && alpm_lab

package packages

/*
#cgo LDFLAGS: -lalpm
#include <alpm.h>
#include <alpm_list.h>
#include <stdint.h>
#include <stdlib.h>

int darfinos_lab_set_question_callback(alpm_handle_t *handle, void *context);
int darfinos_lab_question_type(alpm_question_t *question);
void darfinos_lab_answer(alpm_question_t *question, int answer);
char *darfinos_lab_dependency(alpm_question_t *question);
alpm_list_t *darfinos_lab_providers(alpm_question_t *question);
int darfinos_lab_prepare(alpm_handle_t *handle);
*/
import "C"

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"runtime/cgo"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

type labPackage = ProviderCandidate
type labProviderRequirement = ProviderRequirement

type labPreparation struct {
	Add, Remove          []labPackage
	ProviderRequirements []labProviderRequirement
 Before map[string]string
}

type labQuestions struct {
	choices      map[string]string
	used         map[string]bool
	requirements []labProviderRequirement
	unresolvable bool
	err          error
}

func privateLabInfo(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	stat := info.Sys().(*syscall.Stat_t)
	if int(stat.Uid) != os.Geteuid() || info.Mode().Perm()&0022 != 0 ||
		(!info.IsDir() && (!info.Mode().IsRegular() || stat.Nlink != 1)) {
		return nil, errors.New("o laboratório requer arquivos próprios sem links ou escrita por terceiros")
	}
	return info, nil
}

func labRelative(base, path string) (string, bool) {
	relative, err := filepath.Rel(base, path)
	return relative, err == nil && relative != "." && relative != ".." &&
		!strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func labPath(base, path string, directory bool) (string, error) {
	if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
		return "", errors.New("caminho de laboratório inválido")
	}
	clean := filepath.Clean(path)
	relative, inside := labRelative(base, clean)
	if !inside {
		return "", errors.New("caminho fora do laboratório")
	}
	parts := strings.Split(relative, string(filepath.Separator))
	current := base
	for index, part := range parts {
		current = filepath.Join(current, part)
		info, err := privateLabInfo(current)
		last := index == len(parts)-1
		if last && !directory && errors.Is(err, fs.ErrNotExist) {
			return clean, nil
		}
		if err != nil || info.IsDir() != (directory || !last) {
			return "", errors.New("caminho de laboratório inseguro ou inexistente")
		}
	}
	return clean, nil
}

func labServer(base, server string) (string, error) {
	parsed, err := url.Parse(server)
	if err != nil || parsed.Scheme != "file" || parsed.Opaque != "" || parsed.Host != "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return "", errors.New("o laboratório aceita apenas servidores locais file://")
	}
	path, err := labPath(base, parsed.Path, true)
	if err != nil {
		return "", err
	}
	return (&url.URL{Scheme: "file", Path: path}).String(), nil
}

func labDatabaseFingerprint(dbPath string) ([sha256.Size]byte, error) {
	digest := sha256.New()
	err := filepath.WalkDir(dbPath, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := privateLabInfo(path)
		if err != nil || info.IsDir() || path == filepath.Join(dbPath, "db.lck") {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		fmt.Fprintf(digest, "%q:%d:", path, info.Size())
		count, err := io.Copy(digest, file)
		if err != nil {
			return err
		}
		if count != info.Size() {
			return errors.New("índice alterado durante a leitura")
		}
		return nil
	})
	return [sha256.Size]byte(digest.Sum(nil)), err
}

func labError(handle *C.alpm_handle_t, operation string) error {
	return fmt.Errorf("%s: %s", operation, C.GoString(C.alpm_strerror(C.alpm_errno(handle))))
}

func withLabString(value string, apply func(*C.char) C.int) C.int {
	cValue := C.CString(value)
	defer C.free(unsafe.Pointer(cValue))
	return apply(cValue)
}

func labSignature(policy signaturePolicy) C.int {
	var flags C.int
	if policy.Package.Check {
		flags |= C.ALPM_SIG_PACKAGE
		if policy.Package.Optional {
			flags |= C.ALPM_SIG_PACKAGE_OPTIONAL
		}
		if policy.Package.TrustAll {
			flags |= C.ALPM_SIG_PACKAGE_MARGINAL_OK | C.ALPM_SIG_PACKAGE_UNKNOWN_OK
		}
	}
	if policy.Database.Check {
		flags |= C.ALPM_SIG_DATABASE
		if policy.Database.Optional {
			flags |= C.ALPM_SIG_DATABASE_OPTIONAL
		}
		if policy.Database.TrustAll {
			flags |= C.ALPM_SIG_DATABASE_MARGINAL_OK | C.ALPM_SIG_DATABASE_UNKNOWN_OK
		}
	}
	return flags
}

func labUsage(usage repositoryUsage) C.int {
	var mask C.int
	if usage.Sync {
		mask |= C.ALPM_DB_USAGE_SYNC
	}
	if usage.Search {
		mask |= C.ALPM_DB_USAGE_SEARCH
	}
	if usage.Install {
		mask |= C.ALPM_DB_USAGE_INSTALL
	}
	if usage.Upgrade {
		mask |= C.ALPM_DB_USAGE_UPGRADE
	}
	return mask
}

func labBool(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

func applyLabOptions(handle *C.alpm_handle_t, base string, policy resolvedPolicy) error {
	gpgDir, err := labPath(base, policy.GPGDir, true)
	if err != nil {
		return fmt.Errorf("GPGDir: %w", err)
	}
	logFile, err := labPath(base, policy.LogFile, false)
	if err != nil {
		return fmt.Errorf("LogFile: %w", err)
	}
	cacheDirs := make([]string, 0, len(policy.CacheDirs))
	for _, path := range policy.CacheDirs {
		directory, err := labPath(base, path, true)
		if err != nil {
			return fmt.Errorf("CacheDir: %w", err)
		}
		cacheDirs = append(cacheDirs, directory)
	}
	hookDirs := make([]string, 0, len(policy.HookDirs))
	for _, path := range policy.HookDirs {
		directory, err := labPath(base, path, true)
		if err != nil {
			return fmt.Errorf("HookDir: %w", err)
		}
		hookDirs = append(hookDirs, directory)
	}
	if !labTrustedPackages(policy.Signature) {
		return errors.New("o laboratório exige assinaturas globais de pacote de chaves confiáveis")
	}

	options := []struct {
		name   string
		values []string
		apply  func(*C.char) C.int
	}{
		{"GPGDir", []string{gpgDir}, func(s *C.char) C.int { return C.alpm_option_set_gpgdir(handle, s) }},
		{"LogFile", []string{logFile}, func(s *C.char) C.int { return C.alpm_option_set_logfile(handle, s) }},
		{"Architecture", policy.Architectures, func(s *C.char) C.int { return C.alpm_option_add_architecture(handle, s) }},
		{"CacheDir", cacheDirs, func(s *C.char) C.int { return C.alpm_option_add_cachedir(handle, s) }},
		{"HookDir", hookDirs, func(s *C.char) C.int { return C.alpm_option_add_hookdir(handle, s) }},
		{"IgnorePkg", policy.IgnorePackages, func(s *C.char) C.int { return C.alpm_option_add_ignorepkg(handle, s) }},
		{"IgnoreGroup", policy.IgnoreGroups, func(s *C.char) C.int { return C.alpm_option_add_ignoregroup(handle, s) }},
		{"NoUpgrade", policy.NoUpgrade, func(s *C.char) C.int { return C.alpm_option_add_noupgrade(handle, s) }},
		{"NoExtract", policy.NoExtract, func(s *C.char) C.int { return C.alpm_option_add_noextract(handle, s) }},
	}
	if user := policy.DownloadUser; user != "" {
		if !token.MatchString(user) {
			return errors.New("DownloadUser inválido no laboratório")
		}
		if withLabString(user, func(s *C.char) C.int { return C.alpm_option_set_sandboxuser(handle, s) }) != 0 {
			return labError(handle, "DownloadUser")
		}
	}
	for _, option := range options {
		for _, value := range option.values {
			if strings.IndexByte(value, 0) >= 0 {
				return fmt.Errorf("%s contém valor inválido", option.name)
			}
			if withLabString(value, option.apply) != 0 {
				return labError(handle, option.name)
			}
		}
	}
	if policy.ParallelDownloads == 0 || uint(C.uint(policy.ParallelDownloads)) != policy.ParallelDownloads {
		return errors.New("ParallelDownloads inválido no laboratório")
	}
	scalars := []struct {
		name  string
		apply func() C.int
	}{
		{"SigLevel", func() C.int { return C.alpm_option_set_default_siglevel(handle, labSignature(policy.Signature)) }},
		{"LocalFileSigLevel", func() C.int {
			return C.alpm_option_set_local_file_siglevel(handle, labSignature(policy.LocalFileSignature))
		}},
		{"RemoteFileSigLevel", func() C.int {
			return C.alpm_option_set_remote_file_siglevel(handle, labSignature(policy.RemoteFileSignature))
		}},
		{"ParallelDownloads", func() C.int { return C.alpm_option_set_parallel_downloads(handle, C.uint(policy.ParallelDownloads)) }},
		{"CheckSpace", func() C.int { return C.alpm_option_set_checkspace(handle, labBool(policy.CheckSpace)) }},
		{"DisableDownloadTimeout", func() C.int {
			return C.alpm_option_set_disable_dl_timeout(handle, C.ushort(labBool(policy.DisableDownloadTimeout)))
		}},
		{"DisableSandboxFilesystem", func() C.int {
			return C.alpm_option_set_disable_sandbox_filesystem(handle, C.ushort(labBool(policy.DisableSandboxFilesystem)))
		}},
		{"DisableSandboxSyscalls", func() C.int {
			return C.alpm_option_set_disable_sandbox_syscalls(handle, C.ushort(labBool(policy.DisableSandboxSyscalls)))
		}},
	}
	for _, option := range scalars {
		if option.apply() != 0 {
			return labError(handle, option.name)
		}
	}
	return nil
}

func labTrustedPackages(policy signaturePolicy) bool {
	return policy.Package.Check && !policy.Package.Optional && !policy.Package.TrustAll &&
		(!policy.Database.Check || !policy.Database.TrustAll)
}

func registerLabRepository(handle *C.alpm_handle_t, base, dbPath string, source resolvedRepository) (*C.alpm_db_t, error) {
	if !token.MatchString(source.Name) || source.Name == "local" || len(source.Servers) == 0 {
		return nil, errors.New("repositório de laboratório inválido")
	}
	if !labTrustedPackages(source.Signature) {
		return nil, errors.New("o laboratório exige assinaturas de pacote de chaves confiáveis")
	}
	if _, err := privateLabInfo(filepath.Join(dbPath, "sync", source.Name+".db")); err != nil {
		return nil, fmt.Errorf("índice sync ausente ou inseguro em %s", source.Name)
	}
	name := C.CString(source.Name)
	defer C.free(unsafe.Pointer(name))
	db := C.alpm_register_syncdb(handle, name, labSignature(source.Signature))
	if db == nil {
		return nil, labError(handle, "registro do repositório")
	}
	if C.alpm_db_set_usage(db, labUsage(source.Usage)) != 0 {
		return nil, labError(handle, "Usage")
	}
	for _, server := range source.Servers {
		path, err := labServer(base, server)
		if err != nil {
			return nil, err
		}
		if withLabString(path, func(s *C.char) C.int { return C.alpm_db_add_server(db, s) }) != 0 {
			return nil, labError(handle, "Server")
		}
	}
	for _, server := range source.CacheServers {
		path, err := labServer(base, server)
		if err != nil {
			return nil, err
		}
		if withLabString(path, func(s *C.char) C.int { return C.alpm_db_add_cache_server(db, s) }) != 0 {
			return nil, labError(handle, "CacheServer")
		}
	}
	return db, nil
}

func labPackages(list *C.alpm_list_t, architectures []string) ([]labPackage, error) {
	var packages []labPackage
	for item := list; item != nil; item = item.next {
		pkg := (*C.alpm_pkg_t)(item.data)
		if pkg == nil {
			return nil, errors.New("pacote ausente na resolução")
		}
		db := C.alpm_pkg_get_db(pkg)
		if db == nil {
			return nil, errors.New("repositório ausente na resolução")
		}
		entry := labPackage{
			Name:       C.GoString(C.alpm_pkg_get_name(pkg)),
			Version:    C.GoString(C.alpm_pkg_get_version(pkg)),
			Repository: C.GoString(C.alpm_db_get_name(db)),
		}
		if !token.MatchString(entry.Name) || !version.MatchString(entry.Version) || !token.MatchString(entry.Repository) {
			return nil, errors.New("metadados inválidos na resolução")
		}
		if len(architectures) > 0 {
			arch := C.GoString(C.alpm_pkg_get_arch(pkg))
			if arch != "any" && !slices.Contains(architectures, arch) {
				return nil, fmt.Errorf("arquitetura incompatível no plano de %s", entry.Name)
			}
		}
		packages = append(packages, entry)
	}
	return packages, nil
}

//export darfinosLabQuestion
func darfinosLabQuestion(context unsafe.Pointer, question *C.alpm_question_t) {
	state := cgo.Handle(*(*C.uintptr_t)(context)).Value().(*labQuestions)
	kind := C.darfinos_lab_question_type(question)
	if kind != C.ALPM_QUESTION_SELECT_PROVIDER {
		C.darfinos_lab_answer(question, 0)
		if kind == C.ALPM_QUESTION_REMOVE_PKGS {
			state.unresolvable = true
		} else if state.err == nil {
			state.err = fmt.Errorf("libalpm solicitou uma decisão fora do escopo do laboratório (%d)", kind)
		}
		return
	}

	// libalpm usa o primeiro candidato na ausência de resposta.
	// Um índice negativo recusa a seleção até que haja escolha explícita.
	C.darfinos_lab_answer(question, -1)
	if state.err != nil {
		return
	}
	raw := C.darfinos_lab_dependency(question)
	if raw == nil {
		state.err = errors.New("dependência ausente na escolha de provedor")
		return
	}
	dependency := C.GoString(raw)
	C.free(unsafe.Pointer(raw))
	candidates, err := labPackages(C.darfinos_lab_providers(question), nil)
	if err != nil {
		state.err = err
		return
	}
	choice, exists := state.choices[dependency]
	if !exists {
		state.requirements = append(state.requirements, labProviderRequirement{dependency, candidates})
		return
	}
	chosen := -1
	for index, candidate := range candidates {
		if choice == candidate.Name || choice == candidate.Repository+"/"+candidate.Name {
			if chosen != -1 {
				state.err = fmt.Errorf("provedor ambíguo para %s; indique repositório/pacote", dependency)
				return
			}
			chosen = index
		}
	}
	if chosen < 0 {
		state.err = fmt.Errorf("provedor selecionado indisponível para %s", dependency)
		return
	}
	state.used[dependency] = true
	C.darfinos_lab_answer(question, C.int(chosen))
}

func preparePolicyLab(base string, policy resolvedPolicy, repository, target string, providerChoices map[string]string) (labPreparation,error) {
 return preparePolicyLabReview(base,policy,repository,target,providerChoices,nil)
}
// review executes synchronously on the same handle and native lock. Only the
// tagged synthetic laboratory can invoke this callback. No host executor.
func preparePolicyLabReview(base string, policy resolvedPolicy, repository, target string, providerChoices map[string]string, review func(labPreparation,func()error)error) (result labPreparation, err error) {
	if os.Geteuid() == 0 || !token.MatchString(repository) || !token.MatchString(target) {
		return labPreparation{}, errors.New("o laboratório requer usuário comum e alvo explícito")
	}
	canonical, err := filepath.EvalSymlinks(base)
	if _, inside := labRelative("/tmp", base); err != nil || !inside || canonical != base {
		return labPreparation{}, errors.New("o laboratório requer um diretório privado em /tmp")
	}
	info, err := privateLabInfo(base)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return labPreparation{}, errors.New("diretório do laboratório inseguro")
	}
	root, err := labPath(base, policy.RootDir, true)
	if err != nil {
		return labPreparation{}, fmt.Errorf("RootDir: %w", err)
	}
	dbPath, err := labPath(base, policy.DBPath, true)
	if err != nil {
		return labPreparation{}, fmt.Errorf("DBPath: %w", err)
	}
	_, rootInsideDB := labRelative(dbPath, root)
	if root == dbPath || rootInsideDB {
		return labPreparation{}, errors.New("RootDir e DBPath não identificam uma raiz de laboratório válida")
	}
	for _, name := range []string{"local", "sync"} {
		if _, err := labPath(base, filepath.Join(dbPath, name), true); err != nil {
			return labPreparation{}, fmt.Errorf("diretório %s do índice: %w", name, err)
		}
	}
	if versionInfo, err := privateLabInfo(filepath.Join(dbPath, "local", "ALPM_DB_VERSION")); err != nil || versionInfo.IsDir() {
		return labPreparation{}, errors.New("versão do índice local ausente ou insegura")
	}
	snapshot, err := labDatabaseFingerprint(dbPath)
	if err != nil {
		return labPreparation{}, fmt.Errorf("árvore do índice insegura: %w", err)
	}

	cRoot, cDB := C.CString(root), C.CString(dbPath)
	defer C.free(unsafe.Pointer(cRoot))
	defer C.free(unsafe.Pointer(cDB))
	var initError C.alpm_errno_t
	handle := C.alpm_initialize(cRoot, cDB, &initError)
	if handle == nil {
		return labPreparation{}, fmt.Errorf("libalpm: %s", C.GoString(C.alpm_strerror(initError)))
	}

	state := &labQuestions{choices: providerChoices, used: make(map[string]bool)}
	stateID := cgo.NewHandle(state)
	defer stateID.Delete()
	context := (*C.uintptr_t)(C.malloc(C.size_t(unsafe.Sizeof(C.uintptr_t(0)))))
	defer C.free(unsafe.Pointer(context))
	*context = C.uintptr_t(stateID)
	defer func() {
		if C.alpm_release(handle) != 0 {
			err = errors.Join(&LabFailure{Stage:"release",Code:"release-failed"},err)
			result = labPreparation{}
		}
	}()

	if err := applyLabOptions(handle, base, policy); err != nil {
		return labPreparation{}, err
	}
	if C.darfinos_lab_set_question_callback(handle, unsafe.Pointer(context)) != 0 {
		return labPreparation{}, labError(handle, "configuração de decisões")
	}

	var selected *C.alpm_db_t
	var databases []*C.alpm_db_t
	for _, source := range policy.Repositories {
		db, err := registerLabRepository(handle, base, dbPath, source)
		if err != nil {
			return labPreparation{}, err
		}
		if source.Name == repository && source.Usage.Install {
			selected = db
		}
		databases = append(databases, db)
	}
	if selected == nil {
		return labPreparation{}, errors.New("repositório alvo sem permissão de instalação")
	}
	if C.alpm_trans_init(handle, 0) != 0 {
		if C.alpm_errno(handle)==C.ALPM_ERR_HANDLE_LOCK{return labPreparation{}, &LabFailure{Stage:"prepare",Code:"database-busy"}}
		return labPreparation{}, labError(handle, "lock da transação")
	}
	defer func() {
		if C.alpm_trans_release(handle) != 0 {
			err = errors.Join(&LabFailure{Stage:"release",Code:"release-failed"},err)
			result = labPreparation{}
		}
	}()
	// libalpm validates a repository as part of registration, which must
	// precede alpm_trans_init. Require the same files after acquiring the lock.
	unchanged := func() error {
		current, err := labDatabaseFingerprint(dbPath)
		if err != nil {
			return err
		}
		if current != snapshot {
			return errors.New("índice alterado durante a preparação")
		}
		return nil
	}
	if err := unchanged(); err != nil {
		return labPreparation{}, err
	}
	committing:=false
 defer func() {
		if committing{return}
		if checkErr := unchanged(); checkErr != nil {
			err = errors.Join(err, checkErr)
			result = labPreparation{}
		}
	}()
	for index, db := range databases {
		if C.alpm_db_get_valid(db) != 0 {
			return labPreparation{}, labError(handle, "validação do índice sync "+policy.Repositories[index].Name)
		}
	}
	cTarget := C.CString(target)
	defer C.free(unsafe.Pointer(cTarget))
	pkg := C.alpm_db_get_pkg(selected, cTarget)
	if pkg == nil {
		return labPreparation{}, labError(handle, "localização do alvo")
	}
	if C.alpm_pkg_should_ignore(handle, pkg) != 0 {
		return labPreparation{}, errors.New("alvo bloqueado por IgnorePkg ou IgnoreGroup")
	}
	if C.alpm_add_pkg(handle, pkg) != 0 {
		return labPreparation{}, labError(handle, "adição do alvo ao plano")
	}
 // The commit-capable laboratory always includes the full upgrade of its
 // configured synthetic repositories, never a partial host upgrade.
 if review!=nil && C.alpm_sync_sysupgrade(handle,0)!=0{return labPreparation{},labError(handle,"atualização integral do laboratório")}
 status := C.darfinos_lab_prepare(handle)
	if state.err != nil {
		return labPreparation{}, state.err
	}
	if len(state.requirements) != 0 {
		return labPreparation{ProviderRequirements: state.requirements}, nil
	}
	if status != 0 || state.unresolvable {
		return labPreparation{}, labError(handle, "preparação da transação")
	}
	if len(state.used) != len(providerChoices) {
		return labPreparation{}, errors.New("seleção de provedor sem pergunta correspondente")
	}
	// libalpm checks requested targets before expanding dependencies.
	add, err := labPackages(C.alpm_trans_get_add(handle), policy.Architectures)
	if err != nil {
		return labPreparation{}, err
	}
	remove, err := labPackages(C.alpm_trans_get_remove(handle), nil)
	if err != nil {
		return labPreparation{}, err
	}
	for _, entry := range remove {
		for _, pattern := range policy.HoldPackages {
			matched, err := filepath.Match(pattern, entry.Name)
			if err != nil || matched {
				return labPreparation{}, errors.New("o plano remove um pacote protegido por HoldPkg ou contém uma regra de proteção inválida")
			}
		}
	}
	before:=map[string]string{}
 for _,entry:=range add{
  name:=C.CString(entry.Name)
  installed:=C.alpm_db_get_pkg(C.alpm_get_localdb(handle),name)
  C.free(unsafe.Pointer(name))
  if installed!=nil{v:=C.GoString(C.alpm_pkg_get_version(installed));if !version.MatchString(v){return labPreparation{},errors.New("versão local inválida")};before[entry.Name]=v}
 }
 result=labPreparation{Add: add, Remove: remove, Before:before}
 if review!=nil{
  commit:=func()error{
   if committing{return errors.New("commit repetido")}
   if e:=unchanged();e!=nil{return &LabFailure{Stage:"review",Code:"review-changed"}}
   // No unreviewed removals or packages outside the synthetic fixture.
   if len(remove)!=0||len(add)!=3||len(before)!=0{return errors.New("transação fora da fixture")}
   allowed:=map[string]bool{"darfinos-app-fixture":true,"darfinos-dependency":true}
   for _,v:=range providerChoices{if v=="fixture/darfinos-provider-a"{allowed["darfinos-provider-a"]=true};if v=="fixture/darfinos-provider-b"{allowed["darfinos-provider-b"]=true}}
   for _,a:=range add{if a.Repository!="fixture"||a.Version!="1-1"||!allowed[a.Name]{return errors.New("pacote fora da fixture")}}
   committing=true
   var details *C.alpm_list_t
   status:=C.alpm_trans_commit(handle,&details)
   if details!=nil{C.alpm_list_free(details)}
   if status!=0{return &LabFailure{Stage:"commit",Code:"commit-failed"}}
   if state.err!=nil||state.unresolvable{return &LabFailure{Stage:"commit",Code:"commit-failed"}}
   for _,a:=range add{
    name:=C.CString(a.Name)
    installed:=C.alpm_db_get_pkg(C.alpm_get_localdb(handle),name)
    C.free(unsafe.Pointer(name))
    if installed==nil||C.GoString(C.alpm_pkg_get_version(installed))!=a.Version{return &LabFailure{Stage:"verify",Code:"verify-failed"}}
   }
   return nil
  }
  if e:=review(result,commit);e!=nil{return labPreparation{},e}
 }
 return result,nil
}
