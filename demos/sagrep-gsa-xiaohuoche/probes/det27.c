// det27: -l layered pricing on sci src (507 files, 9.9MB)
#define _GNU_SOURCE
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <dirent.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/stat.h>
#include <pthread.h>
static const char *NEEDLE="allocator"; static size_t NLEN=9;
static char **names; static int nnames, cap;
static void push(char *s){ if(nnames==cap){cap=cap?cap*2:1024; names=realloc(names,cap*sizeof(char*));} names[nnames++]=s; }
static int cmpstr(const void*a,const void*b){return strcmp(*(char*const*)a,*(char*const*)b);}
static void collect(const char *dir){
  DIR *d=opendir(dir); if(!d) return;
  struct dirent **e; int n=scandir(dir,&e,NULL,alphasort);
  if(n<0){closedir(d);return;}
  char **subs=NULL; int ns=0,cs=0;
  for(int i=0;i<n;i++){
    if(e[i]->d_name[0]=='.'&&(e[i]->d_name[1]==0||(e[i]->d_name[1]=='.'&&e[i]->d_name[2]==0))){free(e[i]);continue;}
    char *p; asprintf(&p,"%s/%s",dir,e[i]->d_name);
    if(e[i]->d_type==DT_DIR){ if(ns==cs){cs=cs?cs*2:64;subs=realloc(subs,cs*sizeof(char*));} subs[ns++]=p; }
    else push(p);
    free(e[i]);
  }
  free(e); closedir(d);
  for(int i=0;i<ns;i++){ collect(subs[i]); free(subs[i]); }
  free(subs);
}
static char *readall(const char *p, size_t *len){
  int fd=open(p,O_RDONLY); if(fd<0){*len=0;return NULL;}
  struct stat st; fstat(fd,&st);
  char *b=malloc(st.st_size+1); size_t got=0;
  while(got<(size_t)st.st_size){ ssize_t r=read(fd,b+got,st.st_size-got); if(r<=0)break; got+=r; }
  close(fd); *len=got; return b;
}
static long sink;
static int scanfile(const char *p,int doScan){
  size_t len; char *b=readall(p,&len); if(!b) return 0;
  int hit=0;
  if(doScan) hit = memmem(b,len,NEEDLE,NLEN)!=NULL;
  sink+=len; free(b); return hit;
}
typedef struct{int lo,hi,mode; char *out; size_t olen,ocap; int hits;} Job;
static void *work(void *arg){
  Job *j=arg;
  for(int i=j->lo;i<j->hi;i++){
    if(scanfile(names[i],j->mode>=2)){ j->hits++;
      if(j->mode>=3){ size_t l=strlen(names[i])+1;
        if(j->olen+l>j->ocap){j->ocap=(j->olen+l)*2+4096;j->out=realloc(j->out,j->ocap);}
        memcpy(j->out+j->olen,names[i],l-1); j->out[j->olen+l-1]='\n'; j->olen+=l; }
    }
  }
  return NULL;
}
int main(int argc,char**argv){
  const char *mode=argv[1];
  collect(".");
  if(!strcmp(mode,"walk")){ printf("%d\n",nnames); return 0; }
  if(!strcmp(mode,"seq-read")||!strcmp(mode,"seq-scan")||!strcmp(mode,"seq-full")){
    int m=!strcmp(mode,"seq-read")?1:!strcmp(mode,"seq-scan")?2:3;
    Job j={0,nnames,m,NULL,0,0,0}; work(&j);
    if(m==3) fwrite(j.out,1,j.olen,stdout);
    fprintf(stderr,"hits=%d sink=%ld\n",j.hits,sink); return 0;
  }
  int T=atoi(argv[2]); // par4/par8 over file list, mode full
  pthread_t th[16]; Job jobs[16];
  int per=(nnames+T-1)/T;
  for(int t=0;t<T;t++){ jobs[t]=(Job){t*per, t*per+per>nnames?nnames:t*per+per,3,NULL,0,0,0};
    pthread_create(&th[t],NULL,work,&jobs[t]); }
  for(int t=0;t<T;t++){ pthread_join(th[t],NULL); fwrite(jobs[t].out,1,jobs[t].olen,stdout); }
  return 0;
}
