/**
 * Created by bailu on 2016/5/31.
 */
$(function(){
	var oT=document.getElementById('qt');
    var oUl=document.getElementById('ch-search-sel-ul');    
    var sc=document.getElementById('siteCode');

    var iNow=-1;

    var oldValue='';

    oT.onkeyup=function(ev){
        var oEvent=ev || event;
        if(oEvent.keyCode==40 || oEvent.keyCode==38)return;

        if(oEvent.keyCode==13){
            $(".btn").click();
        }

        $.ajax({
            url:'auto?method=json&siteCode='+sc.value,
            data:{
            	qt:oT.value
            },
            dataType: 'json',
            success:function(json){
                var arr=json;

                oUl.innerHTML='';
                if(arr.length){
                    oUl.style.display='block';
                }else{
                    oUl.style.display='none';
                }

                for(var i=0; i<arr.length; i++){
                    var oLi=document.createElement('li');
                    oLi.innerHTML=arr[i].chinese;
                    oUl.appendChild(oLi);

                    //给li加事件
                    (function(index){
                        oLi.onmouseover=function(){
                            for(var i=0; i<oUl.children.length; i++){
                                oUl.children[i].className='';
                            }
                            this.className='on';
                            iNow=index;
                        };

                        oLi.onclick=function(){
                        	$("#qt").val(this.innerHTML);
                        	$(".btn").click();
                        };
                    })(i);
                }
            }
        });

        oldValue=oT.value;
    };

    //
    oT.onkeydown=function(ev){
        var aLi=oUl.children;
        var oEvent=ev || event;
        if(oEvent.keyCode==40){
            iNow++;
            if(iNow==aLi.length)iNow=-1;

            for(var i=0; i<aLi.length; i++){
                aLi[i].className='';
            }
            if(iNow==-1){
                oT.value=oldValue;
            }else{
                aLi[iNow].className='on';
                oT.value=aLi[iNow].innerHTML;
            }
        }

        if(oEvent.keyCode==38){
            iNow--;
            if(iNow==-2)iNow=aLi.length-1;

            for(var i=0; i<aLi.length; i++){
                aLi[i].className='';
            }
            if(iNow==-1){
                oT.value=oldValue;
            }else{
                aLi[iNow].className='on';
                oT.value=aLi[iNow].innerHTML;
            }
            return false;
        }
    };
})
