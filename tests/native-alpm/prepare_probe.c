/* Test-only probe. Not a privileged worker, never commits, never installed.
 * Uses a private copy of the local DB; no sync DB registration or downloads.
 */
#define _XOPEN_SOURCE 700
#include <alpm.h>
#include <alpm_list.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>
#include <limits.h>
int main(int argc,char **argv){
 if(argc!=2 || geteuid()==0) return 2;
 char base[PATH_MAX],root[PATH_MAX],db[PATH_MAX],lock[PATH_MAX];
 if(!realpath(argv[1],base)||strncmp(base,"/tmp/darfinos-alpm-",19)!=0)return 2;
 struct stat st;
 if(stat(base,&st)||st.st_uid!=geteuid()||(st.st_mode&077))return 2;
 if(snprintf(root,sizeof root,"%s/root/",base)>=(int)sizeof root ||
    snprintf(db,sizeof db,"%s/db/",base)>=(int)sizeof db ||
    snprintf(lock,sizeof lock,"%s/db/db.lck",base)>=(int)sizeof lock)return 2;
 alpm_errno_t err;
 alpm_handle_t *h=alpm_initialize(root,db,&err);
 if(!h){fprintf(stderr,"initialize: %s\n",alpm_strerror(err));return 1;}
 int rc=1,active=0;
 if(alpm_trans_init(h,0)!=0){fprintf(stderr,"lock: %s\n",alpm_strerror(alpm_errno(h)));goto end;}
 active=1;
 if(access(lock,F_OK)!=0){fprintf(stderr,"no native lock\n");goto end;}
 alpm_pkg_t *p=alpm_db_get_pkg(alpm_get_localdb(h),"tree");
 if(!p||alpm_remove_pkg(h,p)!=0)goto end;
 alpm_list_t *details=NULL;
 if(alpm_trans_prepare(h,&details)!=0){fprintf(stderr,"prepare: %s\n",alpm_strerror(alpm_errno(h)));alpm_list_free(details);goto end;}
 alpm_list_free(details);
 if(alpm_list_count(alpm_trans_get_remove(h))!=1||alpm_list_count(alpm_trans_get_add(h))!=0)goto end;
 p=alpm_trans_get_remove(h)->data;
 if(strcmp(alpm_pkg_get_name(p),"tree")!=0)goto end;
 printf("prepared removal: %s %s; native lock held; NO COMMIT\n",alpm_pkg_get_name(p),alpm_pkg_get_version(p));
 rc=0;
 end:
 if(active&&alpm_trans_release(h)!=0)rc=1;
 if(alpm_release(h)!=0)rc=1;
 if(active&&access(lock,F_OK)==0)rc=1;
 return rc;
}
