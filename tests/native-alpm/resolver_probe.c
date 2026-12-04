/* Test-only sync dependency resolution. Private root; never commit. */
#define _XOPEN_SOURCE 700
#include <alpm.h>
#include <alpm_list.h>
#include <stdio.h>
#include <string.h>
#include <stdlib.h>
#include <unistd.h>
#include <sys/stat.h>
#include <limits.h>

struct choices { int asked; };
static void question(void *ctx, alpm_question_t *q) {
 struct choices *c=ctx;
 c->asked++;
 // Record uncertainty. An arbitrary default must never authorize a commit.
 q->any.answer=0;
}
static int private_dir(const char *p){
 struct stat st;return lstat(p,&st)==0&&S_ISDIR(st.st_mode)&&st.st_uid==geteuid()&&!(st.st_mode&077);
}
static int has(alpm_list_t *list,const char *name){
 for(;list;list=list->next)if(!strcmp(alpm_pkg_get_name(list->data),name))return 1;
 return 0;
}
static int prepare(alpm_handle_t *h,alpm_db_t *repo,int explicit_choice){
 int rc=1,active=0;
 struct choices choices={0};
 if(alpm_option_set_questioncb(h,question,&choices)!=0)return 1;
 if(alpm_trans_init(h,0)!=0)return 1;
 active=1;
 alpm_pkg_t *app=alpm_db_get_pkg(repo,"darfinos-app-fixture");
 if(!app)goto end;
 if(explicit_choice){
  alpm_pkg_t *provider=alpm_db_get_pkg(repo,"darfinos-provider-b");
  if(!provider||alpm_add_pkg(h,provider)!=0)goto end;
 }
 if(alpm_add_pkg(h,app)!=0)goto end;
 alpm_list_t *details=NULL;
 int result=alpm_trans_prepare(h,&details);
 alpm_list_free(details);
 if(!explicit_choice){
  if(choices.asked<1)goto end;
  puts("Provider selection required; prepared transaction discarded without commit.");
  rc=0;goto end;
 }
 if(result!=0||choices.asked!=0)goto end;
 alpm_list_t *adds=alpm_trans_get_add(h);
 if(alpm_list_count(adds)!=3||alpm_list_count(alpm_trans_get_remove(h))!=0||
    !has(adds,"darfinos-app-fixture")||!has(adds,"darfinos-dependency")||!has(adds,"darfinos-provider-b"))goto end;
 puts("Exact dependency resolved; explicitly selected provider retained; no commit.");
 rc=0;
 end:
 if(active&&alpm_trans_release(h)!=0)rc=1;
 return rc;
}
int main(int argc,char **argv){
 if(argc!=2||geteuid()==0)return 2;
 char base[PATH_MAX],root[PATH_MAX],db[PATH_MAX];
 if(!realpath(argv[1],base)||strncmp(base,"/tmp/darfinos-resolve-",strlen("/tmp/darfinos-resolve-"))||!private_dir(base))return 2;
 if(snprintf(root,sizeof root,"%s/root",base)>=(int)sizeof root||snprintf(db,sizeof db,"%s/db",base)>=(int)sizeof db||!private_dir(root)||!private_dir(db))return 2;
 alpm_errno_t err;
 alpm_handle_t *h=alpm_initialize(root,db,&err);
 if(!h)return 1;
 int rc=1;
 // Test DB only: standard policy, required package signatures, optional DB
 // signature. No archives are downloaded or installed, no host config altered.
 if(alpm_option_set_default_siglevel(h,ALPM_SIG_PACKAGE|ALPM_SIG_DATABASE|ALPM_SIG_DATABASE_OPTIONAL)!=0||
    alpm_option_add_architecture(h,"x86_64")!=0)goto end;
 alpm_db_t *repo=alpm_register_syncdb(h,"fixture",ALPM_SIG_USE_DEFAULT);
 if(!repo)goto end;
 if(prepare(h,repo,0)!=0||prepare(h,repo,1)!=0)goto end;
 rc=0;
 end:
 if(alpm_release(h)!=0)rc=1;
 return rc;
}
