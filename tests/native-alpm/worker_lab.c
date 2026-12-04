/* Test-only libalpm removal worker. Never root. Never installed.
 * Fixed synthetic package and private fixture root only; no host repositories.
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
#include <signal.h>
#include <poll.h>
#include <errno.h>
#include <time.h>
static int hex(const char *s,size_t n){
 if(strlen(s)!=n)return 0;
 for(size_t i=0;i<n;i++)if(!((s[i]>='0'&&s[i]<='9')||(s[i]>='a'&&s[i]<='f')))return 0;
 return 1;
}
static int private_dir(const char *p){
 struct stat st;return lstat(p,&st)==0&&S_ISDIR(st.st_mode)&&st.st_uid==geteuid()&&!(st.st_mode&077);
}
static int line(char *buf,size_t n){
 struct timespec start,now;
 if(clock_gettime(CLOCK_MONOTONIC,&start)!=0)return -1;
 size_t len=0;
 while(len+1<n){
  if(clock_gettime(CLOCK_MONOTONIC,&now)!=0)return -1;
  long elapsed=(now.tv_sec-start.tv_sec)*1000L+(now.tv_nsec-start.tv_nsec)/1000000L;
  if(elapsed>=130000)return 0;
  struct pollfd p={STDIN_FILENO,POLLIN,0};
  int ready=poll(&p,1,(int)(130000-elapsed));
  if(ready<0&&errno==EINTR)continue;
  if(ready<=0)return 0;
  unsigned char ch;
  ssize_t got=read(STDIN_FILENO,&ch,1);
  if(got<0&&errno==EINTR)continue;
  if(got<=0)return len? -1:0;
  if(ch=='\n'){buf[len]=0;return 1;}
  if(ch!='\t'&&(ch<32||ch>126))return -1;
  buf[len++]=(char)ch;
 }
 return -1;
}
int main(int argc,char **argv){
 if(argc!=2||geteuid()==0)return 2;
 signal(SIGPIPE,SIG_IGN);
 char base[PATH_MAX],root[PATH_MAX],db[PATH_MAX],buf[512],nonce[33],snapshot[65],expected[128];
 if(!realpath(argv[1],base)||strncmp(base,"/tmp/darfinos-worker-",strlen("/tmp/darfinos-worker-"))!=0||!private_dir(base))return 2;
 if(snprintf(root,sizeof root,"%s/root",base)>=(int)sizeof root||snprintf(db,sizeof db,"%s/db",base)>=(int)sizeof db||!private_dir(root)||!private_dir(db))return 2;
 if(line(buf,sizeof buf)!=1)return 2;
 char *save=NULL,*proto=strtok_r(buf,"\t",&save),*op=strtok_r(NULL,"\t",&save),*n=strtok_r(NULL,"\t",&save),*s=strtok_r(NULL,"\t",&save),*name=strtok_r(NULL,"\t",&save);
 if(!proto||!op||!n||!s||!name||strcmp(proto,"DF1")||strcmp(op,"PREPARE")||!hex(n,32)||!hex(s,64)||strcmp(name,"darfinos-fixture")||strtok_r(NULL,"\t",&save))return 2;
 strcpy(nonce,n);strcpy(snapshot,s);
 alpm_errno_t err;alpm_handle_t *h=alpm_initialize(root,db,&err);if(!h)return 1;
 int rc=1,active=0;
 if(alpm_trans_init(h,ALPM_TRANS_FLAG_NOSCRIPTLET)!=0)goto end;
 active=1;
 alpm_pkg_t *p=alpm_db_get_pkg(alpm_get_localdb(h),"darfinos-fixture");
 if(!p||strcmp(alpm_pkg_get_version(p),"1-1")||alpm_remove_pkg(h,p)!=0)goto end;
 alpm_list_t *details=NULL;
 if(alpm_trans_prepare(h,&details)!=0){alpm_list_free(details);goto end;}
 alpm_list_free(details);
 if(alpm_list_count(alpm_trans_get_remove(h))!=1||alpm_list_count(alpm_trans_get_add(h))!=0)goto end;
 printf("DF1\tPREPARED\t%s\t%s\tdarfinos-fixture\t1-1\n",nonce,snapshot);fflush(stdout);
 // EOF cancels a prepared transaction. No implicit commit on disconnect.
 int got=line(buf,sizeof buf);
 if(got==0){rc=0;goto end;}
 snprintf(expected,sizeof expected,"DF1\tCOMMIT\t%s",nonce);
 if(got!=1||strcmp(buf,expected))goto end;
 details=NULL;
 if(alpm_trans_commit(h,&details)!=0){alpm_list_free(details);goto end;}
 alpm_list_free(details);
 printf("DF1\tCOMMITTED\t%s\n",nonce);fflush(stdout);
 snprintf(expected,sizeof expected,"DF1\tVERIFY\t%s",nonce);
 if(line(buf,sizeof buf)!=1||strcmp(buf,expected))goto end;
 if(alpm_db_get_pkg(alpm_get_localdb(h),"darfinos-fixture"))goto end;
 printf("DF1\tVERIFIED\t%s\n",nonce);fflush(stdout);
 rc=0;
 end:
 if(active&&alpm_trans_release(h)!=0)rc=1;
 if(alpm_release(h)!=0)rc=1;
 return rc;
}
