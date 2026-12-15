#include "boostdeck_assignments.h"
#include <assert.h>
#include <unistd.h>

int main() {
    char path[]="/tmp/boost-assign-XXXXXX";
    int fd=mkstemp(path);assert(fd>=0);close(fd);
    unsigned char signals[2][kBoostDeckSlots];bool diesel,hidden;
    loadBoostDeckAssignments("/not-present",signals,diesel,hidden,true);
    assert(!diesel && !hidden && signals[1][1]==BD_TORQUE);
    unsigned char b4[59]={'B',4,1,1,1};
    for (unsigned p=0;p<2;++p) for (unsigned page=0;page<3;++page)
        for (unsigned i=0;i<9;++i) b4[5+(p*3+page)*9+i]=static_cast<unsigned char>(page==1 ? BD_REL_TORQUE_DDE : BD_RPM);
    assert(savePersistentBytes(path,b4,sizeof b4));
    loadBoostDeckAssignments(path,signals,diesel,hidden,true);
    assert(diesel && hidden && signals[1][8]==BD_REL_TORQUE_DDE);
    assert(boostDeckSelectionMask(signals[1],true,false,true)==BD_BIT(BD_REL_TORQUE_DDE));
    assert(saveBoostDeckAssignments(path,signals,diesel,hidden));
    unsigned char bytes[22];FILE* f=fopen(path,"rb");
    assert(f && fread(bytes,1,sizeof bytes,f)==sizeof bytes && fgetc(f)==EOF);fclose(f);
    assert(bytes[1]==5);
    loadBoostDeckAssignments(path,signals,diesel,hidden,true);
    assert(diesel && hidden && signals[1][8]==BD_REL_TORQUE_DDE);
    b4[4]=3;assert(savePersistentBytes(path,b4,sizeof b4));
    loadBoostDeckAssignments(path,signals,diesel,hidden,true);
    assert(!diesel && !hidden && signals[1][1]==BD_TORQUE);
    signals[0][0]=BD_LOAD;signals[1][0]=BD_LOAD;
    assert(migrateN57EngineLoad(signals) && signals[0][0]==BD_LOAD && signals[1][0]==BD_TORQUE);
    assert(boostDeckSignalHidden(BD_LOAD,true,false,true));
    assert(!boostDeckSignalHidden(BD_LOAD,false,false,true));
    assert(boostDeckSignalHidden(BD_ADBLUE,true,true,true));
    assert(!boostDeckSignalHidden(BD_ADBLUE,true,false,true));
    for (unsigned version=1;version<=3;++version) {
        unsigned char legacy[25]={'B',static_cast<unsigned char>(version),1,1};
        const unsigned offset=version==3 ? 4 : 3,stride=version==1 ? 11 : 9;
        const size_t length=offset+2*stride;
        for (unsigned p=0;p<2;++p) for (unsigned i=0;i<stride;++i)
            legacy[offset+p*stride+i]=static_cast<unsigned char>(i==0 ? BD_BATTERY : BD_RPM);
        assert(savePersistentBytes(path,legacy,length));
        loadBoostDeckAssignments(path,signals,diesel,hidden,true);
        assert(diesel && hidden==(version==3) && signals[1][0]==BD_BATTERY);
        assert(savePersistentBytes(path,legacy,length-1));
        loadBoostDeckAssignments(path,signals,diesel,hidden,true);
        assert(!diesel && !hidden && signals[1][0]==BD_BOOST);
    }
    // Active gauges: a switched-off slot leaves the polling mask; the file is separate and per profile.
    const unsigned char slots[kBoostDeckSlots]={BD_BOOST,BD_RPM,BD_BOOST,BD_IAT,BD_RAIL,BD_MAF,BD_COOLANT,BD_MAP,BD_TORQUE};
    assert(boostDeckSelectionMask(slots,true,false,true)==boostDeckSelectionMask(slots,true,false,true,kBoostDeckAllSlots));
    assert(boostDeckSelectionMask(slots,true,false,true,(1u<<0)|(1u<<1))==(BD_BIT(BD_BOOST)|BD_BIT(BD_RPM)));
    assert(boostDeckSelectionMask(slots,true,false,true,1u<<2)==BD_BIT(BD_BOOST));  // duplicates still poll once
    assert(boostDeckSelectionMask(slots,true,false,true,0)==0);
    unsigned enabled[2]={0,0};
    loadBoostDeckEnabled("/not-present",enabled);
    assert(enabled[0]==kBoostDeckAllSlots && enabled[1]==kBoostDeckAllSlots);
    enabled[0]=0x1ff;enabled[1]=0x103;
    assert(saveBoostDeckEnabled(path,enabled));
    unsigned char raw[7];FILE* saved=fopen(path,"rb");
    assert(saved && fread(raw,1,sizeof raw,saved)==6);fclose(saved);
    assert(raw[0]=='E' && raw[1]==1 && raw[2]==0xff && raw[3]==0x01 && raw[4]==0x03 && raw[5]==0x01);
    enabled[0]=enabled[1]=0;
    loadBoostDeckEnabled(path,enabled);
    assert(enabled[0]==0x1ff && enabled[1]==0x103);
    enabled[1]=0x200;assert(!saveBoostDeckEnabled(path,enabled));
    const unsigned char bad[][6]={{'E',1,0,4,0,0},{'E',2,0,0,0,0},{'X',1,0,0,0,0}};
    for (unsigned i=0;i<sizeof bad/sizeof bad[0];++i) {
        assert(savePersistentBytes(path,bad[i],sizeof bad[i]));
        loadBoostDeckEnabled(path,enabled);
        assert(enabled[0]==kBoostDeckAllSlots && enabled[1]==kBoostDeckAllSlots);
    }
    assert(savePersistentBytes(path,raw,5));  // truncated
    enabled[0]=enabled[1]=0;loadBoostDeckEnabled(path,enabled);
    assert(enabled[0]==kBoostDeckAllSlots && enabled[1]==kBoostDeckAllSlots);
    assert(unlink(path)==0);
    puts("BoostDeck single-panel settings: B1-B5 validation, B4 startup migration, N57 availability and active gauges OK");
}
